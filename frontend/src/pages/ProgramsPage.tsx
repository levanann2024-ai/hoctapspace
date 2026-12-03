import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { api } from '../api/client'
import type { Program, ProgramStatus } from '../api/types'
import { STATUS_LABEL } from '../api/types'
import { isReadOnlyViewer, useAuth } from '../auth'
import { PageHeader, PreviewNotice } from '../components/Layout'
import { IconPlus } from '../components/icons'
import { EmptyState, ErrorAlert, Loading, Modal } from '../components/ui'

const STATUS_BADGE: Record<ProgramStatus, string> = {
  draft: 'badge',
  published: 'badge badge-success',
  archived: 'badge badge-warning',
}

export function ProgramsPage() {
  const navigate = useNavigate()
  const { user, previewMode } = useAuth()
  const readOnly = isReadOnlyViewer(user)
  const [programs, setPrograms] = useState<Program[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Program | null>(null)
  const [deletingId, setDeletingId] = useState<string | null>(null)

  const load = useCallback(async (term: string) => {
    setLoading(true)
    try {
      setPrograms(await api.listPrograms({ search: term }))
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Không tải được danh sách')
    } finally {
      setLoading(false)
    }
  }, [])

  const remove = async (program: Program) => {
    if (!confirm(`Xoá lớp học "${program.title}" cùng toàn bộ nội dung và ghi danh liên quan? Thao tác này không thể hoàn tác.`)) return
    setError(null)
    setDeletingId(program.id)
    try {
      await api.deleteProgram(program.id)
      setPrograms((current) => current.filter((p) => p.id !== program.id))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Không xoá được lớp học')
    } finally {
      setDeletingId(null)
    }
  }

  useEffect(() => {
    if (previewMode) {
      setLoading(false)
      return
    }
    const timer = setTimeout(() => load(search), search ? 250 : 0)
    return () => clearTimeout(timer)
  }, [search, load, previewMode])

  return (
    <>
      <PageHeader
        title="Lớp học"
        subtitle={readOnly ? 'Xem danh sách lớp học (chế độ Giám sát)' : 'Tạo và sắp xếp nội dung đào tạo theo cấu trúc cây'}
        actions={!readOnly && (
          <button className="btn btn-primary" disabled={previewMode} onClick={() => setCreating(true)}>
            <IconPlus /> Lớp học mới
          </button>
        )}
      />

      <div className="page-body">
        <PreviewNotice />
        <div className="toolbar">
          <input
            className="grow"
            type="text"
            placeholder="Tìm theo tên hoặc mã lớp học…"
            value={search}
            disabled={previewMode}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>

        <ErrorAlert message={error} />

        {loading ? <Loading /> : programs.length === 0 ? (
          <div className="card">
            <EmptyState title={previewMode ? 'Danh sách lớp học chưa được tải' : 'Chưa có lớp học nào'}>
              {!previewMode && <p>Bấm “Lớp học mới” để tạo lớp học đầu tiên.</p>}
            </EmptyState>
          </div>
        ) : (
          <div className="card">
            <table>
              <thead>
                <tr>
                  <th>Mã</th>
                  <th>Tên lớp học</th>
                  <th>Trạng thái</th>
                  <th>Nội dung</th>
                  <th>Học sinh</th>
                  {!readOnly && <th>Thao tác</th>}
                </tr>
              </thead>
              <tbody>
                {programs.map((p) => (
                  <tr
                    key={p.id}
                    style={{ cursor: 'pointer' }}
                    onClick={() => navigate(`/quan-tri/chuong-trinh/${p.slug}`)}
                  >
                    <td className="mono tiny">{p.code}</td>
                    <td>
                      <b>{p.title}</b>
                      {p.description && <div className="tiny muted">{p.description}</div>}
                    </td>
                    <td><span className={STATUS_BADGE[p.status]}>{STATUS_LABEL[p.status]}</span></td>
                    <td className="tiny muted">{p.lessonCount} bài học - {p.assignmentCount} bài tập</td>
                    <td className="tiny muted">{p.enrollmentCount}</td>
                    {!readOnly && (
                      <td>
                        <div className="row" style={{ gap: 6, flexWrap: 'nowrap' }}>
                          <button
                            type="button"
                            className="btn btn-ghost btn-sm"
                            disabled={previewMode || deletingId === p.id}
                            aria-label={`Sửa mã, tên và trạng thái lớp ${p.title}`}
                            onClick={(e) => {
                              e.stopPropagation()
                              setEditing(p)
                            }}
                          >
                            Sửa
                          </button>
                          <button
                            type="button"
                            className="btn btn-danger btn-sm"
                            disabled={previewMode || deletingId === p.id}
                            aria-label={`Xoá lớp ${p.title}`}
                            onClick={(e) => {
                              e.stopPropagation()
                              void remove(p)
                            }}
                          >
                            {deletingId === p.id ? 'Đang xoá…' : 'Xoá'}
                          </button>
                        </div>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {creating && (
        <CreateProgramModal
          onClose={() => setCreating(false)}
          onCreated={(p) => navigate(`/quan-tri/chuong-trinh/${p.slug}`)}
        />
      )}
      {editing && (
        <EditProgramModal
          program={editing}
          onClose={() => setEditing(null)}
          onUpdated={(updated) => {
            setPrograms((current) => current.map((p) => p.id === updated.id ? updated : p))
            setEditing(null)
          }}
        />
      )}
    </>
  )
}

function EditProgramModal({
  program, onClose, onUpdated,
}: {
  program: Program
  onClose: () => void
  onUpdated: (p: Program) => void
}) {
  const [code, setCode] = useState(program.code)
  const [title, setTitle] = useState(program.title)
  const [status, setStatus] = useState<ProgramStatus>(program.status)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    const trimmedCode = code.trim()
    const trimmedTitle = title.trim()
    if (!trimmedCode) {
      setError('Mã lớp học không được để trống')
      return
    }
    if (!trimmedTitle) {
      setError('Tên lớp học không được để trống')
      return
    }
    setBusy(true)
    setError(null)
    try {
      onUpdated(await api.updateProgram(program.id, { code: trimmedCode, title: trimmedTitle, status }))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Không cập nhật được lớp học')
      setBusy(false)
    }
  }

  return (
    <Modal
      title="Sửa lớp học"
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>Huỷ</button>
          <button className="btn btn-primary" form="edit-program" disabled={busy}>
            {busy ? 'Đang lưu…' : 'Lưu thay đổi'}
          </button>
        </>
      }
    >
      <ErrorAlert message={error} />
      <form id="edit-program" onSubmit={submit}>
        <div className="field">
          <label htmlFor="edit-program-code">Mã lớp học</label>
          <input
            id="edit-program-code"
            type="text"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            required
          />
          <div className="hint">Mã lớp học phải khác các lớp khác.</div>
        </div>
        <div className="field">
          <label htmlFor="edit-program-title">Tên lớp học</label>
          <input
            id="edit-program-title"
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            required
          />
        </div>
        <div className="field">
          <label htmlFor="edit-program-status">Trạng thái</label>
          <select
            id="edit-program-status"
            value={status}
            onChange={(e) => setStatus(e.target.value as ProgramStatus)}
          >
            <option value="draft">Bản nháp</option>
            <option value="published">Đã xuất bản</option>
            <option value="archived">Lưu trữ</option>
          </select>
        </div>
      </form>
    </Modal>
  )
}

function CreateProgramModal({
  onClose, onCreated,
}: {
  onClose: () => void
  onCreated: (p: Program) => void
}) {
  const { user } = useAuth()
  const [code, setCode] = useState('')
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [status, setStatus] = useState<ProgramStatus>('draft')
  const [allowSelfEnroll, setAllowSelfEnroll] = useState(false)
  const [isDefaultCourse, setIsDefaultCourse] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      onCreated(await api.createProgram({
        code: code.trim(), title: title.trim(), description, status, allowSelfEnroll, isDefaultCourse,
      }))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Không tạo được lớp học')
      setBusy(false)
    }
  }

  return (
    <Modal
      title="Lớp học mới"
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose}>Huỷ</button>
          <button className="btn btn-primary" form="create-program" disabled={busy}>
            {busy ? 'Đang tạo…' : 'Tạo lớp học'}
          </button>
        </>
      }
    >
      <ErrorAlert message={error} />
      <form id="create-program" onSubmit={submit}>
        <div className="field">
          <label htmlFor="p-code">Mã lớp học</label>
          <input
            id="p-code" type="text" value={code}
            onChange={(e) => setCode(e.target.value)}
            placeholder="VD: ATTP-2026" required
          />
          <div className="hint">Mã không trùng nhau, dùng để tra cứu nhanh.</div>
        </div>
        <div className="field">
          <label htmlFor="p-title">Tên lớp học</label>
          <input
            id="p-title" type="text" value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="VD: An toàn thực phẩm 2026" required
          />
        </div>
        <div className="field">
          <label htmlFor="p-desc">Mô tả</label>
          <textarea id="p-desc" value={description} onChange={(e) => setDescription(e.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="p-status">Trạng thái</label>
          <select id="p-status" value={status} onChange={(e) => setStatus(e.target.value as ProgramStatus)}>
            <option value="draft">Bản nháp — chỉ người quản lý thấy</option>
            <option value="published">Đã xuất bản — học sinh được ghi danh sẽ thấy</option>
            <option value="archived">Lưu trữ</option>
          </select>
        </div>
        <label className="checkbox">
          <input
            type="checkbox" checked={allowSelfEnroll}
            onChange={(e) => setAllowSelfEnroll(e.target.checked)}
          />
          Cho học sinh tự ghi danh
        </label>
        <div className="hint">
          Bật thì lớp học xuất hiện ở mục “Khám phá lớp học”, học sinh tự bấm đăng ký.
        </div>

        {user?.role === 'admin' && (
          <div className="field" style={{ marginTop: 14 }}>
            <label className="checkbox">
              <input
                type="checkbox" checked={isDefaultCourse}
                onChange={(e) => setIsDefaultCourse(e.target.checked)}
              />
              Lớp học mặc định
            </label>
            <div className="hint">
              Tự động hiện trong “Lớp học của tôi” của <b>mọi người dùng</b> ngay khi xuất bản, không
              cần ghi danh. Dùng cho nội dung bắt buộc như định hướng nhân viên mới. Chỉ admin đặt được.
            </div>
          </div>
        )}
      </form>
    </Modal>
  )
}
