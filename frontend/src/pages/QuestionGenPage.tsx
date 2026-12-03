import { useEffect, useState } from 'react'

import { api } from '../api/client'
import type { Program, TreeNode } from '../api/types'
import { useAuth } from '../auth'
import { PageHeader, PreviewNotice } from '../components/Layout'
import { ExportQuestionsButtons } from '../components/ExportButtons'
import { GenerateQuestionsModal } from '../components/GenerateQuestionsModal'
import { readAIState, writeAIState } from '../components/aiLocalState'
import { IconSparkles } from '../components/icons'
import { ErrorAlert, Loading } from '../components/ui'

const flatten = (nodes: TreeNode[]): TreeNode[] => nodes.flatMap((n) => [n, ...flatten(n.children)])

interface QuestionGenPageSnapshot {
  version: 1
  programId: string
  nodeId: string
  open: boolean
}

function isQuestionGenPageSnapshot(value: unknown): value is QuestionGenPageSnapshot {
  return typeof value === 'object' && value !== null
    && 'version' in value && value.version === 1
    && 'programId' in value && typeof value.programId === 'string'
    && 'nodeId' in value && typeof value.nodeId === 'string'
    && 'open' in value && typeof value.open === 'boolean'
}

/**
 * Màn hình ra đề bằng AI đứng riêng (mục 3.4.2): giáo viên chọn lớp học và bài
 * tập đích trước, sau đó dùng lại chính khối tạo câu hỏi AI vẫn dùng trong
 * trình soạn bài tập — tránh phải mở bài tập ra mới ra đề được.
 */
export function QuestionGenPage() {
  const { user, previewMode } = useAuth()
  const storageKey = !previewMode && user && (user.role === 'student' || user.role === 'trainer')
    ? `eduflow:ai-generation-page:${user.id}`
    : undefined
  const [programs, setPrograms] = useState<Program[]>([])
  const [programId, setProgramId] = useState('')
  const [assignments, setAssignments] = useState<TreeNode[]>([])
  const [nodeId, setNodeId] = useState('')
  const [loading, setLoading] = useState(true)
  const [loadingTree, setLoadingTree] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [open, setOpen] = useState(false)
  const [restoredKey, setRestoredKey] = useState<string | null>(null)
  const [storageWarning, setStorageWarning] = useState<string | null>(null)
  // Bài tập vừa được lưu câu hỏi trong phiên này — cây nội dung đã tải chưa có số câu mới.
  const [imported, setImported] = useState<Set<string>>(new Set())

  useEffect(() => {
    if (!storageKey) {
      setRestoredKey(null)
      setStorageWarning(null)
      return
    }

    const stored = readAIState(storageKey)
    setStorageWarning(stored.error)
    if (stored.value !== null) {
      if (isQuestionGenPageSnapshot(stored.value)) {
        setProgramId(stored.value.programId)
        setNodeId(stored.value.nodeId)
        setOpen(stored.value.open)
      } else {
        setStorageWarning('Bản lưu trang tạo đề trên thiết bị này không hợp lệ.')
      }
    }
    setRestoredKey(storageKey)
  }, [storageKey])

  useEffect(() => {
    if (!storageKey || restoredKey !== storageKey) return
    const warning = writeAIState(storageKey, {
      version: 1, programId, nodeId, open,
    } satisfies QuestionGenPageSnapshot)
    if (warning) setStorageWarning(warning)
  }, [nodeId, open, programId, restoredKey, storageKey])

  useEffect(() => {
    if (previewMode) {
      setLoading(false)
      return
    }
    api.listPrograms()
      .then((list) => {
        setPrograms(list)
        setProgramId((current) => current || list[0]?.id || '')
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Không tải được lớp học'))
      .finally(() => setLoading(false))
  }, [previewMode])

  useEffect(() => {
    if (previewMode) {
      setAssignments([])
      setNodeId('')
      setLoadingTree(false)
      return
    }
    if (!programId) { setAssignments([]); setNodeId(''); return }
    let active = true
    setLoadingTree(true)
    api.getTree(programId)
      .then((tree) => {
        if (!active) return
        const items = flatten(tree).filter((n) => n.kind === 'assignment')
        setAssignments(items)
        setNodeId((current) => items.some((item) => item.id === current) ? current : items[0]?.id || '')
      })
      .catch((err) => { if (active) setError(err instanceof Error ? err.message : 'Không tải được cây nội dung') })
      .finally(() => { if (active) setLoadingTree(false) })
    return () => { active = false }
  }, [programId, previewMode])

  const selectedAssignment = assignments.find((n) => n.id === nodeId)
  const hasQuestions = !!selectedAssignment
    && ((selectedAssignment.assignment?.questionCount ?? 0) > 0 || imported.has(selectedAssignment.id))

  if (loading) return <Loading label="Đang tải…" />

  return (
    <>
      <PageHeader
        title="Tạo đề bằng AI"
        subtitle="Chọn lớp học và bài tập đích, AI sẽ soạn câu hỏi để bạn duyệt rồi lưu thẳng vào bài tập đó."
      />

      <div className="page-body">
        <PreviewNotice />
        <ErrorAlert message={error} />
        {storageWarning && <div className="alert alert-error">{storageWarning}</div>}
        {notice && <div className="alert alert-success">{notice}</div>}

        <div className="panel">
          {programs.length === 0 ? (
            <p className="muted tiny">{previewMode ? 'Danh sách lớp học chưa được tải trong chế độ xem trước.' : 'Bạn chưa phụ trách lớp học nào để ra đề.'}</p>
          ) : (
            <>
              <div className="row">
                <div className="field">
                  <label>Lớp học</label>
                  <select value={programId} onChange={(e) => setProgramId(e.target.value)}>
                    {programs.map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}
                  </select>
                </div>
                <div className="field grow">
                  <label>Bài tập đích</label>
                  <select value={nodeId} onChange={(e) => setNodeId(e.target.value)} disabled={loadingTree || assignments.length === 0}>
                    {assignments.length === 0 && <option value="">{loadingTree ? 'Đang tải…' : 'Chưa có bài tập nào trong lớp này'}</option>}
                    {assignments.map((n) => <option key={n.id} value={n.id}>{n.title}</option>)}
                  </select>
                </div>
              </div>

              <div className="wrap-gap" style={{ alignItems: 'center' }}>
                <button
                  className="btn btn-primary"
                  disabled={!selectedAssignment}
                  onClick={() => setOpen(true)}
                >
                  <IconSparkles /> Ra đề cho bài tập này
                </button>
                {selectedAssignment && hasQuestions && (
                  <ExportQuestionsButtons nodeId={selectedAssignment.id} onError={setError} />
                )}
              </div>
              <p className="hint">
                Cần bài tập khác? Vào <b>Lớp học</b> để tạo bài tập mới rồi quay lại đây chọn.
              </p>
            </>
          )}
        </div>
      </div>

      {open && selectedAssignment && (
        <GenerateQuestionsModal
          nodeId={selectedAssignment.id}
          defaultTopic={selectedAssignment.title}
          onClose={() => setOpen(false)}
          onImported={(count) => {
            setOpen(false)
            setImported((prev) => new Set(prev).add(selectedAssignment.id))
            setNotice(`Đã lưu ${count} câu vào bài tập "${selectedAssignment.title}". Bạn có thể xuất đề ra Word ngay bên dưới.`)
          }}
        />
      )}
    </>
  )
}
