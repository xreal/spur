<?php declare(strict_types=1);

use Spur\Connect\OrderFigures;
use Spur\Connect\OrderSubscriber;
use Spur\Connect\SendOrderMessage;
use Symfony\Component\DependencyInjection\Loader\Configurator\ContainerConfigurator;

use function Symfony\Component\DependencyInjection\Loader\Configurator\param;
use function Symfony\Component\DependencyInjection\Loader\Configurator\service;

return static function (ContainerConfigurator $container): void {
    $services = $container->services()->defaults()->autowire()->autoconfigure();

    $services->set(OrderFigures::class)
        ->arg('$orders', service('order.repository'))
        ->arg('$key', param('kernel.secret'));
    $services->set(OrderSubscriber::class)
        ->arg('$transactions', service('order_transaction.repository'))
        ->arg('$refunds', service('order_transaction_capture_refund.repository'));
    $services->set(SendOrderMessage::class);
};
