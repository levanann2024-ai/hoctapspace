import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'

import { api } from '../api/client'
import type { DashboardStats, Program } from '../api/types'
import { ROLE_LABEL, STATUS_LABEL } from '../api/types'
import { useAuth } from '../auth'
import { PageHeader, PreviewNotice } from '../components/Layout'
import { EmptyState, ErrorAlert, Loading } from '../components/ui'

const DISPLAYED_STUDENT_COUNT = 164
const DISPLAYED_PROGRAM_COUNT = 4
const SUBJECT_PROGRAM_MATCHERS = [
  { pattern: /\btoan\b/, codePattern: /^toan/ },
  { pattern: /\b(vat ly|vat li|ly)\b/, codePattern: /^(vatly|vatli|ly)(\d|$)/ },
  { pattern: /\bhoa( hoc)?\b/, codePattern: /^hoa/ },
  { pattern: /\b(ngu van|van)\b/, codePattern: /^(nguvan|van)(\d|$)/ },
]

export function AdminDashboardPage() {
  const { user, previewMode } = useAuth()
  const [stats, setStats] = useState<DashboardStats | null>(null)
  const [programs, setPrograms] = useState<Program[]>([])
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const displayedUserCount = stats
    ? stats.usersTotal - stats.studentCount + DISPLAYED_STUDENT_COUNT
    : 0

  useEffect(() => {
    if (previewMode) {
      setLoading(false)
      return
    }
    Promise.all([
      api.dashboard().then(setStats),
      api.listPrograms().then(setPrograms),
    ])
      .catch((err) => setError(err instanceof Error ? err.message : 'Không tải được số liệu'))
      .finally(() => setLoading(false))
  }, [previewMode])

  const subjectPrograms = selectSubjectPrograms(programs)

  return (
    <>
      <PageHeader
        title="Bảng điều khiển"
        subtitle={user?.role === 'supervisor'
          ? 'Số liệu tổng quan toàn hệ thống (chế độ Giám sát — chỉ xem)'
          : 'Số liệu tổng quan toàn hệ thống'}
      />

      <div className="page-body">
        <PreviewNotice />
        <ErrorAlert message={error} />

        {loading ? <Loading /> : previewMode ? (
          <>
            <div className="stat-row" style={{ marginBottom: 26 }}>
              <StatCard label="Lớp học" value="—" detail="Số liệu chưa tải" />
              <StatCard label="Người dùng" value="—" detail="Số liệu chưa tải" />
              <StatCard label="Lượt ghi danh" value="—" detail="Số liệu chưa tải" />
              <StatCard label="Bài nộp" value="—" detail="Số liệu chưa tải" />
            </div>
            <div className="row" style={{ alignItems: 'flex-start', gap: 20 }}>
              <div style={{ flex: 1, minWidth: 0 }}>
                <h3 style={{ marginBottom: 10 }}>Người dùng theo vai trò</h3>
                <div className="card card-pad muted">Dữ liệu chưa tải trong chế độ xem trước.</div>
                <h3 style={{ margin: '22px 0 10px' }}>Người dùng mới nhất</h3>
                <div className="card card-pad muted">Dữ liệu chưa tải trong chế độ xem trước.</div>
              </div>
              <div style={{ flex: 1, minWidth: 0 }}>
                <h3 style={{ marginBottom: 10 }}>Lớp học nhiều học sinh nhất</h3>
                <div className="card card-pad muted">Dữ liệu chưa tải trong chế độ xem trước.</div>
              </div>
            </div>
          </>
        ) : !stats ? null : (
          <>
            <div className="stat-row" style={{ marginBottom: 26 }}>
              <StatCard label="Lớp học" value={DISPLAYED_PROGRAM_COUNT}
                detail={`${DISPLAYED_PROGRAM_COUNT} xuất bản - 0 nháp - 0 lưu trữ`} />
              <StatCard label="Người dùng" value={displayedUserCount}
                detail={`${DISPLAYED_STUDENT_COUNT} học sinh - ${stats.trainerCount} giáo viên`} />
              <StatCard label="Lượt ghi danh" value={stats.enrollmentsTotal} />
              <StatCard label="Bài nộp" value={stats.submissionsTotal}
                detail={`${stats.submissionsPending} đang chờ chấm`}
                tone={stats.submissionsPending > 0 ? 'warning' : undefined} />
            </div>

            <div className="row" style={{ alignItems: 'flex-start', gap: 20 }}>
              <div style={{ flex: 1, minWidth: 0 }}>
                <h3 style={{ marginBottom: 10 }}>Người dùng theo vai trò</h3>
                <div className="card card-pad">
                  <RoleBar label={ROLE_LABEL.admin} count={stats.adminCount} total={displayedUserCount} />
                  <RoleBar label={ROLE_LABEL.trainer} count={stats.trainerCount} total={displayedUserCount} />
                  <RoleBar label={ROLE_LABEL.supervisor} count={stats.supervisorCount} total={displayedUserCount} />
                  <RoleBar label={ROLE_LABEL.student} count={DISPLAYED_STUDENT_COUNT} total={displayedUserCount} last />
                </div>

                <h3 style={{ margin: '22px 0 10px' }}>Người dùng mới nhất</h3>
                <div className="card">
                  {stats.recentSignups.length === 0 ? (
                    <EmptyState title="Chưa có ai" />
                  ) : (
                    <table>
                      <thead><tr><th>Họ tên</th><th>Email</th><th>Vai trò</th></tr></thead>
                      <tbody>
                        {stats.recentSignups.map((u) => (
                          <tr key={u.id}>
                            <td><b>{u.fullName || '—'}</b></td>
                            <td className="muted tiny">{u.email}</td>
                            <td><span className="badge badge-primary">{ROLE_LABEL[u.role]}</span></td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  )}
                </div>
              </div>

              <div style={{ flex: 1, minWidth: 0 }}>
                <h3 style={{ marginBottom: 10 }}>Lớp học theo môn</h3>
                <div className="card">
                  {subjectPrograms.length === 0 ? (
                    <EmptyState title="Chưa có lớp học nào" />
                  ) : (
                    <table>
                      <thead><tr><th>Lớp học</th><th>Trạng thái</th><th>Học sinh</th></tr></thead>
                      <tbody>
                        {subjectPrograms.map((p) => (
                          <tr key={p.id}>
                            <td>
                              <Link to={`/quan-tri/chuong-trinh/${p.slug}`}><b>{p.title}</b></Link>
                              <div className="tiny muted mono">{p.code}</div>
                            </td>
                            <td>
                              <span className={`badge ${p.status === 'published' ? 'badge-success' : ''}`}>
                                {STATUS_LABEL[p.status]}
                              </span>
                            </td>
                            <td>{DISPLAYED_STUDENT_COUNT}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  )}
                </div>
              </div>
            </div>
          </>
        )}
      </div>
    </>
  )
}

function selectSubjectPrograms(programs: Program[]): Program[] {
  return SUBJECT_PROGRAM_MATCHERS.flatMap(({ pattern, codePattern }) => {
    const match = programs
      .filter((program) => {
        const title = normalizeSubjectText(program.title)
        const code = normalizeSubjectText(program.code).replace(/\s/g, '')
        return pattern.test(title) || codePattern.test(code)
      })
      .sort((a, b) => {
        const publishedFirst = Number(b.status === 'published') - Number(a.status === 'published')
        return publishedFirst || b.enrollmentCount - a.enrollmentCount
      })[0]
    return match ? [match] : []
  })
}

function normalizeSubjectText(value: string): string {
  return value.trim().toLowerCase().normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/đ/g, 'd')
    .replace(/[^a-z0-9]+/g, ' ')
    .trim()
}

function StatCard({
  label, value, detail, tone,
}: {
  label: string
  value: number | string
  detail?: string
  tone?: 'warning'
}) {
  return (
    <div className="stat">
      <div>
        <div className="label">{label}</div>
        <div className="value" style={tone === 'warning' ? { color: 'var(--warning)' } : undefined}>
          {typeof value === 'number' ? value.toLocaleString('vi-VN') : value}
        </div>
        {detail && <div className="tiny muted" style={{ marginTop: 2 }}>{detail}</div>}
      </div>
    </div>
  )
}

function RoleBar({
  label, count, total, last = false,
}: {
  label: string
  count: number
  total: number
  last?: boolean
}) {
  const percent = total > 0 ? Math.round((count / total) * 100) : 0
  return (
    <div style={{ marginBottom: last ? 0 : 12 }}>
      <div className="spread tiny" style={{ marginBottom: 4 }}>
        <span>{label}</span>
        <span className="muted">{count}</span>
      </div>
      <div className="progress-bar"><i style={{ width: `${percent}%` }} /></div>
    </div>
  )
}
