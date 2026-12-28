/** A password a person can read out and type: about 75 bits, without look-alike characters. */
export function newPassword(): string {
  const letters = Array.from(crypto.getRandomValues(new Uint8Array(15)), (b) => 'abcdefghijkmnpqrstuvwxyz23456789'[b & 31])
  return [0, 5, 10].map((at) => letters.slice(at, at + 5).join('')).join('-')
}
