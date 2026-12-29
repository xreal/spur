<?php declare(strict_types=1);

namespace Spur\Connect;

use Shopware\Core\Framework\MessageQueue\AsyncMessageInterface;

/**
 * One thing that happened to an order, on its way to Spur. It waits in Shopware's queue, so Spur being away never
 * holds up a checkout, and keeps its id through every retry, so Spur books it once.
 */
final class OrderMessage implements AsyncMessageInterface
{
    /**
     * @param array<string, int|string|null> $figures
     */
    public function __construct(
        public readonly string $id,
        public readonly string $salesChannelId,
        public readonly array $figures,
    ) {
    }
}
