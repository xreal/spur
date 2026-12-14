import { Menu } from '@base-ui/react/menu';
import { Check } from 'lucide-react';
import type { ReactNode } from 'react';

type Choice = { label: string; value: string; icon?: ReactNode };

export default function Options({
    label,
    caption = label,
    value,
    children,
    items,
    onChange,
    className = 'control',
    align = 'end',
}: {
    label: string;
    /** Heading inside the menu, when the trigger's name also carries the current choice. */
    caption?: string;
    value: string;
    children: ReactNode;
    items: Choice[];
    onChange: (value: string) => void;
    className?: string;
    align?: 'start' | 'end';
}) {
    return (
        <Menu.Root>
            <Menu.Trigger aria-label={label} className={className}>
                {children}
            </Menu.Trigger>
            <Menu.Portal>
                <Menu.Positioner align={align} sideOffset={6} className="overlay">
                    <Menu.Popup className="floating options">
                        <div className="caption">{caption}</div>
                        <Menu.RadioGroup value={value} onValueChange={onChange}>
                            {items.map((item) => (
                                <Menu.RadioItem closeOnClick key={item.value} value={item.value} className="option">
                                    {item.icon}
                                    {item.label}
                                    <Menu.RadioItemIndicator className="ms-auto">
                                        <Check size={15} />
                                    </Menu.RadioItemIndicator>
                                </Menu.RadioItem>
                            ))}
                        </Menu.RadioGroup>
                    </Menu.Popup>
                </Menu.Positioner>
            </Menu.Portal>
        </Menu.Root>
    );
}
