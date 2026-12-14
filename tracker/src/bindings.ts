import { ATTRIBUTE_PREFIX } from './brand'

// Every data-spur-* attribute of an element, keyed in snake_case:
// data-spur-shipping-method="dhl" becomes { shipping_method: 'dhl' }.
export function bindingsOf(element: Element) {
  const bindings: Record<string, string> = {}

  for (const { name, value } of Array.from(element.attributes)) {
    if (name.startsWith(ATTRIBUTE_PREFIX)) bindings[name.slice(ATTRIBUTE_PREFIX.length).replace(/-/g, '_')] = value
  }

  return bindings
}

export const selector = (binding: string) => `[${ATTRIBUTE_PREFIX}${binding}]`
