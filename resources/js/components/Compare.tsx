import { Menu } from '@base-ui/react/menu';
import { ArrowLeftRight, Check, ChevronDown } from 'lucide-react';
import { dated, type Comparing } from '@/lib/period';

const list = new Intl.ListFormat('en', { type: 'conjunction' });

/** What the period is held against: up to two earlier stretches, or none. A third takes the place of the second. */
export default function Compare({ comparing }: { comparing: Comparing }) {
    const { choices, chosen, most, choose } = comparing;
    const names = choices.filter((c) => chosen.includes(c.key)).map((c) => c.inText);

    function toggle(key: string) {
        if (chosen.includes(key)) choose(chosen.filter((c) => c !== key));
        else choose([...chosen.slice(0, most - 1), key]);
    }

    return (
        <Menu.Root>
            <Menu.Trigger className="control compare-with">
                <ArrowLeftRight />
                <span>
                    <span className="sr-only">Compare </span>
                    {names.length ? 'vs. ' + list.format(names) : 'No comparison'}
                </span>
                <ChevronDown size={14} />
            </Menu.Trigger>
            <Menu.Portal>
                <Menu.Positioner align="start" sideOffset={6} collisionPadding={8} className="overlay">
                    <Menu.Popup className="floating options">
                        <div className="caption">Two at most, a third replaces the second</div>
                        {choices.map(({ key, name, period }) => (
                            <Menu.CheckboxItem
                                key={key}
                                className="option"
                                checked={chosen.includes(key)}
                                onCheckedChange={() => toggle(key)}
                            >
                                {name}
                                <small>{dated(period)}</small>
                                <Menu.CheckboxItemIndicator className="option-check" keepMounted>
                                    <Check size={15} />
                                </Menu.CheckboxItemIndicator>
                            </Menu.CheckboxItem>
                        ))}
                        <Menu.Separator className="option-line" />
                        <Menu.CheckboxItem
                            className="option"
                            checked={!chosen.length}
                            closeOnClick
                            onCheckedChange={() => choose([])}
                        >
                            No comparison
                            <Menu.CheckboxItemIndicator className="option-check" keepMounted>
                                <Check size={15} />
                            </Menu.CheckboxItemIndicator>
                        </Menu.CheckboxItem>
                    </Menu.Popup>
                </Menu.Positioner>
            </Menu.Portal>
        </Menu.Root>
    );
}
