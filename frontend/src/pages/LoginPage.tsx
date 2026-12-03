import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'

import { api } from '../api/client'
import { useAuth } from '../auth'
import { ErrorAlert, SuccessAlert } from '../components/ui'
import { IconBook, IconEye, IconEyeOff, IconGrade, IconGoogle, IconTask, IconUsers } from '../components/icons'
import { Logo } from '../components/Logo'

type Mode = 'login' | 'register' | 'forgot'

export function LoginPage() {
  const { signIn, signInWithToken, register } = useAuth()
  const [params, setParams] = useSearchParams()

  const [mode, setMode] = useState<Mode>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [fullName, setFullName] = useState('')
  const [note, setNote] = useState('')
  const [remember, setRemember] = useState(true)

  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [config, setConfig] = useState({
    googleEnabled: false, signupEnabled: false, signupAllowedDomains: '',
  })

  useEffect(() => {
    api.authConfig().then(setConfig).catch(() => undefined)
  }, [])

  // Backend chuyển hướng về đây kèm token sau khi đăng nhập Google thành công.
  useEffect(() => {
    const token = params.get('token')
    const err = params.get('error')
    if (err) {
      setError(err)
      setParams({}, { replace: true })
      return
    }
    if (token) {
      setBusy(true)
      signInWithToken(token)
        .catch(() => setError('Không xác thực được phiên đăng nhập Google'))
        .finally(() => { setBusy(false); setParams({}, { replace: true }) })
    }
  }, [params, setParams, signInWithToken])

  const switchMode = (next: Mode) => {
    setMode(next)
    setShowPassword(false)
    setError(null)
    setNotice(null)
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    setNotice(null)
    setBusy(true)

    try {
      if (mode === 'forgot') {
        const res = await api.forgotPassword(email.trim(), note.trim())
        setNotice(res.message)
        setNote('')
        return
      }

      if (mode === 'register') {
        await register({ email: email.trim(), fullName: fullName.trim(), password }, remember)
      } else {
        await signIn(email.trim(), password, remember)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Không thực hiện được, vui lòng thử lại')
    } finally {
      setBusy(false)
    }
  }

  const title = mode === 'register' ? 'Đăng ký tài khoản'
    : mode === 'forgot' ? 'Quên mật khẩu' : 'Đăng nhập'

  return (
    <div className="login-wrap">
      <div className="login-hero">
        <div className="login-hero-badge">
          <img
            className="login-hero-logo"
            src="/logo-tran-phu.jpg"
            alt="Logo Trường THPT Trần Phú - Hoàn Kiếm"
          />
          <div>
            <div className="school-tag">Trường THPT</div>
            <div className="school-name">Trần Phú - Hoàn Kiếm</div>
          </div>
        </div>
        <p className="login-hero-kicker">Cổng học tập trực tuyến</p>
        <h1>Học tập ở trường.<br /><span>Ôn tập trực tuyến.</span></h1>
        <p className="tagline">
          Thầy cô đăng bài, giao bài tập. Học sinh xem nội dung và nộp bài theo từng lớp.
        </p>
        <div className="login-hero-features">
          <div className="login-hero-feature">
            <span className="login-hero-feature-icon"><IconBook size={18} /></span>
            <div><b>Bài giảng</b><span>Nội dung và tài liệu theo lớp</span></div>
          </div>
          <div className="login-hero-feature">
            <span className="login-hero-feature-icon"><IconTask size={18} /></span>
            <div><b>Bài tập</b><span>Giao bài, nộp bài, nhận xét</span></div>
          </div>
          <div className="login-hero-feature">
            <span className="login-hero-feature-icon"><IconGrade size={18} /></span>
            <div><b>Kết quả học tập</b><span>Điểm số và tiến độ học tập</span></div>
          </div>
          <div className="login-hero-feature">
            <span className="login-hero-feature-icon"><IconUsers size={18} /></span>
            <div><b>Lớp học</b><span>Dành cho học sinh và giáo viên</span></div>
          </div>
        </div>
      </div>

      <div className="login-panel">
      <div className="card login-card">
        <div style={{ marginBottom: 20 }}>
          <Logo size={44} />
        </div>
        <h1>{title}</h1>
        <p className="lead">Hệ thống đào tạo trực tuyến</p>

        <ErrorAlert message={error} />
        <SuccessAlert message={notice} />

        <form onSubmit={submit}>
          {mode === 'register' && (
            <div className="field">
              <label htmlFor="fullName">Họ và tên</label>
              <input
                id="fullName" type="text" autoComplete="name" value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                placeholder="Nguyễn Văn A" required
              />
            </div>
          )}

          <div className="field">
            <label htmlFor="email">Email</label>
            <input
              id="email"
              type="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="ten@congty.vn"
              required
            />
            {mode === 'register' && config.signupAllowedDomains && (
              <div className="hint">Chỉ nhận email thuộc: {config.signupAllowedDomains}</div>
            )}
          </div>

          {mode !== 'forgot' && (
            <div className="field">
              <label htmlFor="password">Mật khẩu</label>
              <div className="password-input">
                <input
                  id="password"
                  type={showPassword ? 'text' : 'password'}
                  autoComplete={mode === 'register' ? 'new-password' : 'current-password'}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
                <button
                  type="button"
                  className="password-toggle"
                  aria-label={showPassword ? 'Ẩn mật khẩu' : 'Hiện mật khẩu'}
                  aria-pressed={showPassword}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => setShowPassword((visible) => !visible)}
                >
                  {showPassword ? <IconEyeOff size={18} /> : <IconEye size={18} />}
                </button>
              </div>
              {mode === 'register' && (
                <div className="hint">Ít nhất 8 ký tự, nên có cả chữ và số.</div>
              )}
            </div>
          )}

          {mode === 'forgot' && (
            <div className="field">
              <label htmlFor="note">Lời nhắn cho quản trị viên</label>
              <textarea
                id="note" value={note} rows={2}
                onChange={(e) => setNote(e.target.value)}
                placeholder="VD: em là học sinh lớp 11A2, quên mật khẩu ạ"
              />
              <div className="hint">
                Hệ thống chưa gửi email tự động. Yêu cầu của bạn sẽ được chuyển tới quản trị viên
                để cấp lại mật khẩu.
              </div>
            </div>
          )}

          {mode !== 'forgot' && (
            <label className="checkbox" style={{ marginBottom: 14 }}>
              <input
                type="checkbox"
                checked={remember}
                onChange={(e) => setRemember(e.target.checked)}
              />
              Ghi nhớ đăng nhập trên thiết bị này
            </label>
          )}

          <button className="btn btn-primary btn-block" disabled={busy}>
            {busy ? 'Đang xử lý…'
              : mode === 'register' ? 'Tạo tài khoản'
                : mode === 'forgot' ? 'Gửi yêu cầu' : 'Đăng nhập'}
          </button>
        </form>

        {mode === 'login' && config.googleEnabled && (
          <>
            <div className="divider">hoặc</div>
            {/* Điều hướng cả trang: luồng OAuth phải rời khỏi ứng dụng. */}
            <a className="btn btn-block btn-google" href="/api/auth/google/start">
              <IconGoogle /> Đăng nhập bằng Google
            </a>
          </>
        )}

        <div className="login-links">
          {mode === 'login' ? (
            <>
              <button type="button" className="linkish" onClick={() => switchMode('forgot')}>
                Quên mật khẩu?
              </button>
              {config.signupEnabled ? (
                <button type="button" className="linkish" onClick={() => switchMode('register')}>
                  Đăng ký tài khoản mới
                </button>
              ) : (
                <span className="hint">Chưa có tài khoản? Liên hệ quản trị viên để được cấp.</span>
              )}
            </>
          ) : (
            <button type="button" className="linkish" onClick={() => switchMode('login')}>
              ← Quay lại đăng nhập
            </button>
          )}
        </div>
      </div>
      </div>
    </div>
  )
}
