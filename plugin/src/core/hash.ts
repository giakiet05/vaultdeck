/**
 * Computes the lowercase hex SHA-256 of a string's UTF-8 bytes, matching the
 * server's hash of the uploaded content. Uses Web Crypto, available in Obsidian
 * desktop, Obsidian mobile and Node.
 *
 * @param text note content.
 * @returns 64 hex characters.
 */
export async function sha256Hex(text: string): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, "0")).join("");
}
