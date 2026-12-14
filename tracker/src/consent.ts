// Consent lives in memory only: the server owns the Tier 2 cookie.
export function createConsent() {
  let granted: boolean | undefined

  return {
    state: () => granted,

    decide(choice: unknown) {
      if (choice === 'denied') granted = false
      else if (choice === 'granted' && navigator.globalPrivacyControl !== true) granted = true
    },
  }
}

declare global {
  interface Navigator {
    globalPrivacyControl?: boolean
  }
}
