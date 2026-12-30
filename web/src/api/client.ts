import type { Error as ErrorBody } from "./types"

/** An API refusal: the server's message, the code of a refusal the UI acts on (api.Error), and the whole answer. */
export class ApiError extends Error {
  code?: string
  status?: number
  body?: unknown
  constructor(message: string, code?: string, status?: number, body?: unknown) {
    super(message)
    this.code = code
    this.status = status
    this.body = body
  }
}

/** How long an answer serves the next part of a page that asks for the same. */
export const FRESH = 5_000

/** Fetches from Guildhall and throws an ApiError carrying the server's message on failure. */
async function request(path: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(path, init)
  if (!res.ok) {
    const err = (await res.json().catch(() => null)) as ErrorBody | null
    throw new ApiError(err?.error ?? `Request failed (${res.status})`, err?.code, res.status, err)
  }
  return res
}

async function json<T>(res: Response): Promise<T> {
  // Some replies carry no body, such as 202 Accepted for a destroy.
  const text = await res.text()
  return (text ? JSON.parse(text) : undefined) as T
}

/** Calls the Guildhall JSON API: a GET, or with a body a POST. */
export async function api<T>(path: string, body?: unknown): Promise<T> {
  return json<T>(await request(path, body === undefined ? undefined : {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
  }))
}

/** A GET, with the tag of its answer: another answer has another one. */
export async function tagged<T>(path: string) {
  const res = await request(path)
  return { data: await json<T>(res), tag: res.headers.get("ETag") ?? undefined }
}

/** Posts a file as it is. */
export const upload = async <T>(path: string, file: Blob, review?: string): Promise<T> => json<T>(await request(path, { method: "POST", headers: review ? { "X-Guildhall-Review": review } : undefined, body: file }))

/** Reads a file's bytes. */
export const bytes = async (path: string): Promise<ArrayBuffer> => (await request(path)).arrayBuffer()
