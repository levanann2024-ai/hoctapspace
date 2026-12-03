import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'

import { ApiError, api, getToken, setToken } from './api/client'
import type { Role, User } from './api/types'

interface AuthState {
  user: User | null
  loading: boolean
  signIn: (email: string, password: string, remember?: boolean) => Promise<User>
  signInWithToken: (token: string, remember?: boolean) => Promise<User>
  /** Tự đăng ký tài khoản; đăng nhập luôn sau khi tạo xong. */
  register: (body: { email: string; fullName: string; password: string }, remember?: boolean) => Promise<User>
  signOut: () => void
  refresh: () => Promise<void>
  previewMode: boolean
}

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children, previewRole }: { children: ReactNode; previewRole?: Role }) {
  const previewUser = useMemo<User | null>(() => previewRole ? ({
    id: 'preview-user',
    email: 'preview@local.invalid',
    fullName: 'Xem trước',
    avatarUrl: '',
    role: previewRole,
    isActive: true,
    mustChangePassword: false,
    hasPassword: false,
    hasGoogle: false,
    lastLoginAt: null,
    createdAt: '',
  }) : null, [previewRole])
  const [user, setUser] = useState<User | null>(previewUser)
  const [loading, setLoading] = useState(!previewUser)

  // Khôi phục phiên từ token đã lưu khi tải lại trang.
  useEffect(() => {
    if (previewUser) return
    if (!getToken()) {
      setLoading(false)
      return
    }
    api.me()
      .then(setUser)
      .catch((err) => {
        if (err instanceof ApiError && (err.status === 401 || err.status === 403)) setToken(null)
      })
      .finally(() => setLoading(false))
  }, [previewUser])

  const signIn = useCallback(async (email: string, password: string, remember = true) => {
    if (previewUser) throw new Error('Đăng nhập đã tắt trong chế độ xem trước')
    const res = await api.login(email, password)
    setToken(res.token, remember)
    setUser(res.user)
    return res.user
  }, [previewUser])

  const signInWithToken = useCallback(async (token: string, remember = true) => {
    if (previewUser) throw new Error('Đăng nhập đã tắt trong chế độ xem trước')
    setToken(token, remember)
    const me = await api.me()
    setUser(me)
    return me
  }, [previewUser])

  const register = useCallback(async (
    body: { email: string; fullName: string; password: string }, remember = true,
  ) => {
    if (previewUser) throw new Error('Đăng ký đã tắt trong chế độ xem trước')
    const res = await api.register(body)
    setToken(res.token, remember)
    setUser(res.user)
    return res.user
  }, [previewUser])

  const signOut = useCallback(() => {
    if (previewUser) {
      setUser(previewUser)
      return
    }
    setToken(null)
    setUser(null)
  }, [previewUser])

  const refresh = useCallback(async () => {
    if (previewUser) return
    setUser(await api.me())
  }, [previewUser])

  const value = useMemo(
    () => ({
      user, loading, signIn, signInWithToken, register, signOut, refresh,
      previewMode: previewUser !== null,
    }),
    [user, loading, signIn, signInWithToken, register, signOut, refresh, previewUser],
  )
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth phải nằm trong AuthProvider')
  return ctx
}

/** Người quản lý nội dung: quản trị viên và giáo viên — thấy nút sửa/xoá/tạo mới. */
export function canManageContent(user: User | null) {
  return user?.role === 'admin' || user?.role === 'trainer'
}

/**
 * Vào được khu vực quản lý: quản lý nội dung cộng thêm vai trò Giám sát —
 * họ xem được mọi thứ nhưng giao diện phải ẩn hết nút sửa/xoá/tạo mới.
 * Dùng canManageContent() cho các thao tác ghi để phân biệt hai nhóm này.
 */
export function canAccessAdminArea(user: User | null) {
  return canManageContent(user) || user?.role === 'supervisor'
}

/** Chỉ Giám sát mới cần chế độ đọc — admin/trainer luôn sửa được nội dung họ đang xem. */
export function isReadOnlyViewer(user: User | null) {
  return user?.role === 'supervisor'
}
