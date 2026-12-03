export interface AIStateReadResult {
  value: unknown | null
  error: string | null
}

export function readAIState(key: string): AIStateReadResult {
  try {
    const raw = localStorage.getItem(key)
    return { value: raw === null ? null : JSON.parse(raw) as unknown, error: null }
  } catch {
    return { value: null, error: 'Không thể khôi phục trạng thái AI đã lưu trên thiết bị này.' }
  }
}

export function writeAIState(key: string, value: unknown): string | null {
  try {
    localStorage.setItem(key, JSON.stringify(value))
    return null
  } catch {
    return 'Không thể lưu trạng thái AI vào bộ nhớ trình duyệt.'
  }
}

export function removeAIState(key: string): string | null {
  try {
    localStorage.removeItem(key)
    return null
  } catch {
    return 'Không thể xoá trạng thái AI đã lưu trên thiết bị này.'
  }
}
