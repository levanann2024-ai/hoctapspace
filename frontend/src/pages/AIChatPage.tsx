import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { Navigate } from 'react-router-dom'

import { useAIStatus } from '../api/useAIStatus'
import { useAuth } from '../auth'
import { PageHeader } from '../components/Layout'
import { RichContent } from '../components/RichContent'
import { chatSuggestions, useAIChat } from '../components/useAIChat'
import { IconFilePlus, IconMicrophone, IconPlus, IconTrash } from '../components/icons'
import { Loading } from '../components/ui'

const maxPDFBytes = 12 * 1024 * 1024
const maxDocxBytes = 20 * 1024 * 1024

interface SpeechRecognitionLike {
  lang: string
  continuous: boolean
  interimResults: boolean
  onresult: ((event: SpeechTranscriptEvent) => void) | null
  onerror: ((event: SpeechErrorEvent) => void) | null
  onend: (() => void) | null
  start: () => void
  stop: () => void
}

interface SpeechTranscriptEvent extends Event {
  results: ArrayLike<ArrayLike<{ transcript: string }>>
}

interface SpeechErrorEvent extends Event {
  error: string
}

interface WindowWithSpeechRecognition extends Window {
  SpeechRecognition?: new () => SpeechRecognitionLike
  webkitSpeechRecognition?: new () => SpeechRecognitionLike
}

/**
 * Trang "Hỏi trợ lý AI" — bản toàn màn hình của bảng trò chuyện nổi.
 *
 * Ở đây không gắn ngữ cảnh bài học nào: người dùng hỏi chung, còn khi đang học
 * một bài thì bảng nổi trong trình học vẫn gửi kèm mã lớp và mã bài.
 */
export function AIChatPage() {
  const { user } = useAuth()
  const aiStatus = useAIStatus()
  const persistenceKey = user ? `eduflow:ai-chat:page:${user.id}` : undefined
  const {
    history, conversationId, messages, input, setInput, busy, error, sources, persistenceError,
    loadHistory, startNew, openConversation, removeConversation, send, cancelPending,
  } = useAIChat({ persistenceKey })
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const bottomRef = useRef<HTMLDivElement>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const speechRef = useRef<SpeechRecognitionLike | null>(null)
  const [attachment, setAttachment] = useState<File | null>(null)
  const [toolError, setToolError] = useState('')
  const [listening, setListening] = useState(false)

  useEffect(() => {
    loadHistory()
    inputRef.current?.focus()
  }, [loadHistory])

  useEffect(() => cancelPending, [cancelPending])
  useEffect(() => () => speechRef.current?.stop(), [])

  // Luôn cuộn tới lượt trả lời mới nhất.
  useEffect(() => {
    if (messages.length === 0) return
    bottomRef.current?.scrollIntoView({
      behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
      block: 'end',
    })
  }, [messages, busy])

  if (!user) return null
  if (aiStatus === null) return <Loading label="Đang kiểm tra cấu hình AI…" />
  // Máy chủ tắt AI thì trang này không có gì để hiển thị.
  if (!aiStatus.enabled) return <Navigate to="/tong-quan" replace />

  const isStudent = user.role === 'student'
  const suggestions = chatSuggestions(isStudent)

  const askNow = (text: string) => {
    setInput(text)
    inputRef.current?.focus()
  }

  const handleFileChange = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return

    const extension = file.name.split('.').pop()?.toLowerCase()
    if (extension !== 'pdf' && extension !== 'docx') {
      setToolError('Chỉ hỗ trợ tệp PDF hoặc Word (.docx).')
      return
    }
    const maxBytes = extension === 'pdf' ? maxPDFBytes : maxDocxBytes
    if (file.size > maxBytes) {
      setToolError(`Tệp ${extension.toUpperCase()} vượt quá giới hạn ${extension === 'pdf' ? '12 MB' : '20 MB'}.`)
      return
    }

    setToolError('')
    setAttachment(file)
  }

  const toggleListening = () => {
    if (speechRef.current) {
      speechRef.current.stop()
      return
    }

    const browserWindow = window as WindowWithSpeechRecognition
    const SpeechRecognition = browserWindow.SpeechRecognition ?? browserWindow.webkitSpeechRecognition
    if (!SpeechRecognition) {
      setToolError('Trình duyệt này chưa hỗ trợ nhập giọng nói. Hãy thử Chrome hoặc Edge mới nhất.')
      return
    }

    const recognition = new SpeechRecognition()
    recognition.lang = 'vi-VN'
    recognition.continuous = true
    recognition.interimResults = false
    recognition.onresult = (event) => {
      const transcript = Array.from(event.results, (result) => result[0]?.transcript ?? '').join('').trim()
      if (transcript) {
        setInput((current) => current.trimEnd() ? `${current.trimEnd()} ${transcript}` : transcript)
      }
    }
    recognition.onerror = (event) => {
      const messages: Record<string, string> = {
        'not-allowed': 'Bạn cần cho phép trình duyệt sử dụng microphone để nhập giọng nói.',
        'service-not-allowed': 'Trình duyệt không được phép sử dụng dịch vụ nhận dạng giọng nói.',
        'no-speech': 'Không nghe thấy giọng nói. Hãy thử nói lại gần microphone hơn.',
        'audio-capture': 'Không tìm thấy microphone. Hãy kiểm tra thiết bị âm thanh.',
      }
      setToolError(messages[event.error] ?? `Không nhận diện được giọng nói (${event.error}).`)
    }
    recognition.onend = () => {
      speechRef.current = null
      setListening(false)
    }

    try {
      setToolError('')
      speechRef.current = recognition
      setListening(true)
      recognition.start()
    } catch (error) {
      speechRef.current = null
      setListening(false)
      setToolError(error instanceof Error ? `Không thể bật microphone: ${error.message}` : 'Không thể bật microphone.')
    }
  }

  const handleSend = async (event?: FormEvent<HTMLFormElement>) => {
    const sent = await send(event, attachment ?? undefined)
    if (sent) {
      setAttachment(null)
      setToolError('')
    }
  }

  const handleNewConversation = () => {
    startNew()
    setAttachment(null)
    setToolError('')
  }

  return (
    <>
      <PageHeader
        title={isStudent ? 'Trợ lý học tập AI' : 'Trợ lý AI cho giáo viên'}
        subtitle={isStudent
          ? 'Hỏi bài, xin giải thích từng bước. Đây là công cụ hỗ trợ, khi cần chốt kiến thức em hãy hỏi thêm thầy cô.'
          : 'Ý tưởng bài dạy, hoạt động trên lớp và câu hỏi kiểm tra.'}
        actions={
          <button className="btn btn-sm" onClick={handleNewConversation} disabled={busy || (!conversationId && messages.length === 0)}>
            <IconPlus /> Cuộc trò chuyện mới
          </button>
        }
      />

      <div className="page-body">
        <div className="ai-page">
          <section className="ai-page-main card">
            <div className="ai-page-log" role="log" aria-live="polite" aria-busy={busy}>
              {messages.length === 0 && (
                <div className="ai-page-empty">
                  <p className="hint" style={{ marginTop: 0 }}>
                    {isStudent
                      ? 'Trợ lý sẽ gợi ý và giải thích từng bước thay vì đưa ngay đáp án.'
                      : 'Trợ lý hỗ trợ tìm ý tưởng bài học, thiết kế hoạt động và gợi ý câu hỏi kiểm tra.'}
                  </p>
                  <div className="wrap-gap">
                    {suggestions.map((sg) => (
                      <button key={sg} type="button" className="btn btn-sm" onClick={() => askNow(sg)}>{sg}</button>
                    ))}
                  </div>
                </div>
              )}

              {messages.map((m) => (
                <div className={`ai-msg ai-msg-${m.role}`} key={m.id}>
                  {m.role === 'model' ? <RichContent value={m.content} /> : m.content}
                </div>
              ))}

              {sources.length > 0 && (
                <details className="ai-sources">
                  <summary>Nguồn tham khảo đã gửi cho AI ({sources.length})</summary>
                  {sources.map((source) => (
                    <a key={source.nodeId} href={source.url} target="_blank" rel="noreferrer">
                      {source.title}
                      {!source.contentAvailable && <small>Chỉ có mô tả; chưa đọc nội dung tệp/video</small>}
                    </a>
                  ))}
                </details>
              )}
              {busy && <div className="ai-msg ai-msg-model muted">Đang soạn câu trả lời…</div>}
              {error && <div className="alert alert-error">{error}</div>}
              {persistenceError && <div className="alert alert-error">{persistenceError}</div>}
              <div ref={bottomRef} />
            </div>

            <form className="ai-page-foot" onSubmit={(event) => void handleSend(event)}>
              <div className="ai-page-compose">
                {attachment && (
                  <div className="ai-page-attachment">
                    <IconFilePlus />
                    <span title={attachment.name}>{attachment.name}</span>
                    <button
                      type="button"
                      className="ai-page-attachment-remove"
                      onClick={() => setAttachment(null)}
                      aria-label={`Gỡ tệp ${attachment.name}`}
                    >
                      ×
                    </button>
                  </div>
                )}
                {toolError && <p className="ai-page-tool-error" role="alert">{toolError}</p>}
                <div className="ai-page-input-wrap">
                  <textarea
                    ref={inputRef}
                    aria-label="Câu hỏi cho trợ lý AI"
                    maxLength={4000}
                    disabled={busy}
                    value={input}
                    onChange={(e) => setInput(e.target.value)}
                    onKeyDown={(e) => {
                      // Enter gửi, Shift+Enter xuống dòng.
                      if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                        e.preventDefault()
                        void handleSend()
                      }
                    }}
                    placeholder={isStudent ? 'Em muốn hỏi điều gì?' : 'Bạn cần hỗ trợ gì?'}
                    rows={3}
                  />
                  <div className="ai-page-tools">
                    <input
                      ref={fileInputRef}
                      className="ai-page-file-input"
                      type="file"
                      accept=".pdf,.docx,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
                      onChange={handleFileChange}
                      aria-label="Chọn tệp PDF hoặc Word"
                    />
                    <button
                      type="button"
                      className="ai-page-tool-btn"
                      onClick={() => fileInputRef.current?.click()}
                      disabled={busy}
                      title="Đính kèm PDF hoặc Word"
                      aria-label="Đính kèm PDF hoặc Word"
                    >
                      <IconFilePlus />
                    </button>
                    <button
                      type="button"
                      className={`ai-page-tool-btn${listening ? ' recording' : ''}`}
                      onClick={toggleListening}
                      disabled={busy}
                      title={listening ? 'Dừng nhập giọng nói' : 'Nhập bằng giọng nói'}
                      aria-label={listening ? 'Dừng nhập giọng nói' : 'Nhập bằng giọng nói'}
                      aria-pressed={listening}
                    >
                      <IconMicrophone />
                    </button>
                  </div>
                </div>
              </div>
              <button className="btn btn-primary" disabled={busy || !input.trim()}>Gửi</button>
            </form>
          </section>

          <aside className="ai-page-side card">
            <h3 className="ai-page-side-title">Cuộc trò chuyện gần đây</h3>
            {history.length === 0 ? (
              <p className="muted tiny" style={{ margin: 0 }}>Chưa có cuộc trò chuyện nào.</p>
            ) : (
              history.map((c) => (
                <div className={`ai-history-row${c.id === conversationId ? ' active' : ''}`} key={c.id}>
                  <button className="ai-history-item" disabled={busy} onClick={() => openConversation(c.id)}>
                    <span className="ai-history-title">{c.title}</span>
                  </button>
                  <button
                    className="btn btn-ghost btn-sm"
                    onClick={() => removeConversation(c.id)}
                    title="Xoá" aria-label={`Xoá cuộc trò chuyện ${c.title}`} disabled={busy}
                  >
                    <IconTrash />
                  </button>
                </div>
              ))
            )}
          </aside>
        </div>
      </div>
    </>
  )
}
