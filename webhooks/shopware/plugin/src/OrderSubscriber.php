<?php declare(strict_types=1);

namespace Spur\Connect;

use Psr\Log\LoggerInterface;
use Shopware\Core\Checkout\Cart\Event\CheckoutOrderPlacedEvent;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransaction\OrderTransactionDefinition;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransaction\OrderTransactionEntity;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransaction\OrderTransactionStates;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransactionCapture\OrderTransactionCaptureCollection;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransactionCaptureRefund\OrderTransactionCaptureRefundDefinition;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransactionCaptureRefund\OrderTransactionCaptureRefundEntity;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransactionCaptureRefund\OrderTransactionCaptureRefundStates;
use Shopware\Core\Checkout\Order\OrderDefinition;
use Shopware\Core\Checkout\Order\OrderEntity;
use Shopware\Core\Checkout\Order\OrderStates;
use Shopware\Core\Defaults;
use Shopware\Core\Framework\Context;
use Shopware\Core\Framework\DataAbstractionLayer\EntityRepository;
use Shopware\Core\Framework\DataAbstractionLayer\Search\Criteria;
use Shopware\Core\System\StateMachine\Event\StateMachineTransitionEvent;
use Shopware\Core\System\SystemConfig\SystemConfigService;
use Symfony\Component\EventDispatcher\EventSubscriberInterface;
use Symfony\Component\Messenger\MessageBusInterface;

/**
 * Queues a message for Spur when an order is placed, canceled or refunded. A failure is logged and never reaches the
 * checkout or the person working on the order.
 */
final class OrderSubscriber implements EventSubscriberInterface
{
    public function __construct(
        private readonly OrderFigures $figures,
        private readonly EntityRepository $transactions,
        private readonly EntityRepository $refunds,
        private readonly SystemConfigService $config,
        private readonly MessageBusInterface $bus,
        private readonly LoggerInterface $logger,
    ) {
    }

    public static function getSubscribedEvents(): array
    {
        return [
            CheckoutOrderPlacedEvent::class => 'placed',
            StateMachineTransitionEvent::class => 'changed',
        ];
    }

    public function placed(CheckoutOrderPlacedEvent $event): void
    {
        $this->quietly(fn () => $this->queue(
            'order-' . $event->getOrderId(),
            $event->getOrderId(),
            $event->getContext(),
            $this->figures->placed(...),
        ));
    }

    public function changed(StateMachineTransitionEvent $event): void
    {
        if ($event->getContext()->getVersionId() !== Defaults::LIVE_VERSION) {
            return;
        }

        $change = [$event->getEntityName(), $event->getToPlace()->getTechnicalName()];
        $id = $event->getEntityId();
        $context = $event->getContext();

        $this->quietly(fn () => match ($change) {
            [OrderDefinition::ENTITY_NAME, OrderStates::STATE_CANCELLED] => $this->queue('cancellation-' . $id, $id, $context, $this->figures->canceled(...)),
            [OrderTransactionDefinition::ENTITY_NAME, OrderTransactionStates::STATE_REFUNDED] => $this->transactionRefunded($id, $context),
            [OrderTransactionCaptureRefundDefinition::ENTITY_NAME, OrderTransactionCaptureRefundStates::STATE_COMPLETED] => $this->partRefunded($id, $context),
            default => null,
        });
    }

    /**
     * What is left of the payment after the refunds told one by one.
     */
    private function transactionRefunded(string $transactionId, Context $context): void
    {
        $criteria = (new Criteria([$transactionId]))->addAssociation('captures.refunds.stateMachineState');
        $transaction = $this->transactions->search($criteria, $context)->first();
        if (!$transaction instanceof OrderTransactionEntity) {
            return;
        }

        $left = $transaction->getAmount()->getTotalPrice() - $this->alreadyRefunded($transaction->getCaptures());
        if ($left > 0.0) {
            $this->refund('refund-' . $transactionId, $transaction->getOrderId(), $left, $context);
        }
    }

    /**
     * Only payment extensions that keep Shopware's refund records say how much a part was.
     */
    private function partRefunded(string $refundId, Context $context): void
    {
        $criteria = (new Criteria([$refundId]))->addAssociation('transactionCapture.transaction');
        $refund = $this->refunds->search($criteria, $context)->first();
        $orderId = $refund instanceof OrderTransactionCaptureRefundEntity ? $refund->getTransactionCapture()?->getTransaction()?->getOrderId() : null;
        if ($orderId !== null) {
            $this->refund('refund-' . $refundId, $orderId, $refund->getAmount()->getTotalPrice(), $context);
        }
    }

    private function alreadyRefunded(?OrderTransactionCaptureCollection $captures): float
    {
        $refunded = 0.0;
        foreach ($captures ?? [] as $capture) {
            foreach ($capture->getRefunds() ?? [] as $refund) {
                if ($refund->getStateMachineState()?->getTechnicalName() === OrderTransactionCaptureRefundStates::STATE_COMPLETED) {
                    $refunded += $refund->getAmount()->getTotalPrice();
                }
            }
        }

        return round($refunded, 4);
    }

    private function refund(string $messageId, string $orderId, float $amount, Context $context): void
    {
        $this->queue($messageId, $orderId, $context, fn (OrderEntity $order) => $this->figures->refunded($order, $amount));
    }

    /**
     * @param callable(OrderEntity): array<string, int|string|null> $figures
     */
    private function queue(string $messageId, string $orderId, Context $context, callable $figures): void
    {
        $order = $this->figures->find($orderId, $context);
        if ($order !== null && $this->connected($order->getSalesChannelId())) {
            $this->bus->dispatch(new OrderMessage($messageId, $order->getSalesChannelId(), $figures($order)));
        }
    }

    private function connected(string $salesChannelId): bool
    {
        return $this->config->getString('SpurConnect.config.webhookUrl', $salesChannelId) !== ''
            && $this->config->getString('SpurConnect.config.secret', $salesChannelId) !== '';
    }

    private function quietly(callable $tell): void
    {
        try {
            $tell();
        } catch (\Throwable $error) {
            $this->logger->error('Spur was not told about an order: ' . $error->getMessage(), ['exception' => $error]);
        }
    }
}
