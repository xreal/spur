<?php declare(strict_types=1);

namespace Spur\Connect;

use Shopware\Core\Checkout\Cart\LineItem\LineItem;
use Shopware\Core\Checkout\Cart\Price\Struct\CartPrice;
use Shopware\Core\Checkout\Order\Aggregate\OrderTransaction\OrderTransactionStates;
use Shopware\Core\Checkout\Order\OrderEntity;
use Shopware\Core\Framework\Context;
use Shopware\Core\Framework\DataAbstractionLayer\EntityRepository;
use Shopware\Core\Framework\DataAbstractionLayer\Search\Criteria;
use Symfony\Component\Intl\Currencies;

/**
 * Reads the few figures of an order that Spur books. This is everything that leaves the shop: amounts in minor units,
 * the order's id and a one-way hash of the customer's, made with a key only this shop has.
 */
final class OrderFigures
{
    private const CAPTURED = [
        OrderTransactionStates::STATE_PAID,
        OrderTransactionStates::STATE_PARTIALLY_PAID,
        OrderTransactionStates::STATE_REFUNDED,
        OrderTransactionStates::STATE_PARTIALLY_REFUNDED,
    ];

    public function __construct(private readonly EntityRepository $orders, private readonly string $key)
    {
    }

    public function find(string $orderId, Context $context): ?OrderEntity
    {
        $criteria = (new Criteria([$orderId]))
            ->addAssociations(['currency', 'lineItems', 'orderCustomer', 'transactions.stateMachineState']);
        $order = $this->orders->search($criteria, $context)->first();

        return $order instanceof OrderEntity ? $order : null;
    }

    /**
     * @return array<string, int|string|null>
     */
    public function placed(OrderEntity $order): array
    {
        $customerId = $order->getOrderCustomer()?->getCustomerId();

        return [
            ...$this->message('order', $order, $order->getOrderDateTime()),
            ...$this->sales($order),
            'discount' => $this->discount($order),
            'customer' => $customerId ? hash_hmac('sha256', $customerId, $this->key) : null,
        ];
    }

    /**
     * Takes off the order when none of it was paid. Money that was paid comes back as a refund, which says so itself.
     *
     * @return array<string, int|string|null>
     */
    public function canceled(OrderEntity $order): array
    {
        $message = $this->message('cancellation', $order, new \DateTimeImmutable());
        foreach ($order->getTransactions() ?? [] as $transaction) {
            if (\in_array($transaction->getStateMachineState()?->getTechnicalName(), self::CAPTURED, true)) {
                return [...$message, 'total' => 0];
            }
        }

        return [...$message, ...$this->sales($order)];
    }

    /**
     * A refund of the whole order splits like it. One of a part doesn't say what it was for, so it lowers the tax in
     * proportion, as a price reduction does, and the rest counts as goods.
     *
     * @return array<string, int|string|null>
     */
    public function refunded(OrderEntity $order, float $amount): array
    {
        $message = $this->message('refund', $order, new \DateTimeImmutable());
        $sales = $this->sales($order);
        $total = $this->minor($amount, $order);
        if ($total === $sales['total'] || $sales['total'] === 0) {
            return [...$message, ...$sales, 'total' => $total];
        }

        return [
            ...$message,
            'total' => $total,
            'tax' => (int) round($total * $sales['tax'] / $sales['total']),
            'shipping' => 0,
        ];
    }

    /**
     * @return array{type: string, order: string, time: string, currency: string}
     */
    private function message(string $type, OrderEntity $order, \DateTimeInterface $time): array
    {
        return [
            'type' => $type,
            'order' => $order->getId(),
            'time' => $time->format(\DATE_RFC3339),
            'currency' => $this->currency($order),
        ];
    }

    /**
     * @return array{total: int, tax: int, shipping: int}
     */
    private function sales(OrderEntity $order): array
    {
        $shipping = $order->getShippingCosts();
        $shippingNet = $shipping->getTotalPrice() - $this->taxWithin($order, $shipping->getCalculatedTaxes()->getAmount());

        return [
            'total' => $this->minor($order->getAmountTotal(), $order),
            'tax' => $this->minor($order->getPrice()->getCalculatedTaxes()->getAmount(), $order),
            'shipping' => $this->minor($shippingNet, $order),
        ];
    }

    private function discount(OrderEntity $order): int
    {
        $discount = 0.0;
        foreach ($order->getLineItems() ?? [] as $item) {
            $price = $item->getPrice();
            if ($price !== null && \in_array($item->getType(), [LineItem::PROMOTION_LINE_ITEM_TYPE, LineItem::DISCOUNT_LINE_ITEM], true)) {
                $discount -= $price->getTotalPrice() - $this->taxWithin($order, $price->getCalculatedTaxes()->getAmount());
            }
        }

        return max(0, $this->minor($discount, $order));
    }

    private function taxWithin(OrderEntity $order, float $tax): float
    {
        return $order->getTaxStatus() === CartPrice::TAX_STATE_GROSS ? $tax : 0.0;
    }

    private function currency(OrderEntity $order): string
    {
        return $order->getCurrency()?->getIsoCode() ?? throw new \RuntimeException('Order ' . $order->getId() . ' has no currency.');
    }

    private function minor(float $amount, OrderEntity $order): int
    {
        return (int) round($amount * 10 ** Currencies::getFractionDigits($this->currency($order)));
    }
}
