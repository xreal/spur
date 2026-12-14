export type Payload = Record<string, unknown>

export type Track = (name: unknown, payload?: unknown, url?: string) => void
