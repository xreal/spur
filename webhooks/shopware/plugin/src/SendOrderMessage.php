<?php declare(strict_types=1);

namespace Spur\Connect;

use GuzzleHttp\Client;
use Shopware\Core\System\SystemConfig\SystemConfigService;
use Symfony\Component\Messenger\Attribute\AsMessageHandler;

/**
 * Posts an order message, signed as Standard Webhooks. Any answer but success throws, so Shopware's queue tries again
 * and keeps the message among the failed ones in the end.
 */
#[AsMessageHandler]
final class SendOrderMessage
{
    public function __construct(private readonly SystemConfigService $config)
    {
    }

    public function __invoke(OrderMessage $message): void
    {
        $url = $this->config->getString('SpurConnect.config.webhookUrl', $message->salesChannelId);
        $secret = $this->config->getString('SpurConnect.config.secret', $message->salesChannelId);

        $body = json_encode(array_filter($message->figures, static fn ($figure) => $figure !== null), \JSON_THROW_ON_ERROR);
        $timestamp = (string) time();
        $key = base64_decode(substr($secret, \strlen('whsec_')), true) ?: '';
        $signature = base64_encode(hash_hmac('sha256', "$message->id.$timestamp.$body", $key, true));

        (new Client())->post($url, [
            'timeout' => 10,
            'body' => $body,
            'headers' => [
                'Content-Type' => 'application/json',
                'Webhook-Id' => $message->id,
                'Webhook-Timestamp' => $timestamp,
                'Webhook-Signature' => 'v1,' . $signature,
            ],
        ]);
    }
}
