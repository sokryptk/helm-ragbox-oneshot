import { useState, useRef, useEffect, useCallback, type KeyboardEvent, type ChangeEvent } from 'react'
import './App.css'

type MessageRole = 'user' | 'assistant' | 'system'

interface Message {
  id: string
  role: MessageRole
  content: string
}

interface ChatCompletionResponse {
  choices: Array<{ message: { content: string } }>
}

interface IngestResponse {
  message: string
}

const generateId = () => crypto.randomUUID()

async function sendChatRequest(messages: Message[]): Promise<string> {
  const payload = messages.map(({ role, content }) => ({ role, content }))
  const res = await fetch('/v1/chat/completions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ model: 'ragbox', messages: payload }),
  })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  const data: ChatCompletionResponse = await res.json()
  return data.choices[0]?.message?.content ?? ''
}

async function ingestFile(file: File): Promise<string> {
  const form = new FormData()
  form.append('file', file)
  const res = await fetch('/ingest', { method: 'POST', body: form })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  const data: IngestResponse = await res.json()
  return data.message
}

export default function App() {
  const [messages, setMessages] = useState<Message[]>([])
  const [input, setInput] = useState('')
  const [pending, setPending] = useState(false)
  const scrollRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)

  useEffect(() => {
    scrollRef.current?.scrollTo({ top: scrollRef.current.scrollHeight, behavior: 'smooth' })
  }, [messages, pending])

  const appendMessage = useCallback((role: MessageRole, content: string) => {
    const msg: Message = { id: generateId(), role, content }
    setMessages(prev => [...prev, msg])
    return msg
  }, [])

  const handleSend = useCallback(async () => {
    const text = input.trim()
    if (!text || pending) return

    setInput('')
    const userMsg = appendMessage('user', text)
    setPending(true)

    try {
      const allMessages = [...messages, userMsg]
      const reply = await sendChatRequest(allMessages)
      appendMessage('assistant', reply || 'No response')
    } catch (err) {
      appendMessage('assistant', `Error: ${err instanceof Error ? err.message : 'Unknown error'}`)
    } finally {
      setPending(false)
      inputRef.current?.focus()
    }
  }, [input, pending, messages, appendMessage])

  const handleUpload = useCallback(async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    e.target.value = ''

    appendMessage('system', `Uploading ${file.name}...`)

    try {
      const result = await ingestFile(file)
      appendMessage('system', result)
    } catch (err) {
      appendMessage('system', `Upload failed: ${err instanceof Error ? err.message : 'Unknown error'}`)
    }
  }, [appendMessage])

  const handleKeyDown = useCallback((e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      handleSend()
    }
  }, [handleSend])

  return (
    <div className="container">
      <header className="header">
        <h1 className="title">RAGBox</h1>
        <label className="upload">
          <span>Upload</span>
          <input type="file" accept=".txt,.md,.json,.csv" onChange={handleUpload} />
        </label>
      </header>

      <main className="chat" ref={scrollRef}>
        {messages.length === 0 ? (
          <div className="empty">Upload a document and ask questions</div>
        ) : (
          messages.map(msg => (
            <div key={msg.id} className={`message message--${msg.role}`}>
              {msg.content}
            </div>
          ))
        )}
        {pending && <div className="message message--assistant message--pending">Thinking...</div>}
      </main>

      <footer className="input-bar">
        <textarea
          ref={inputRef}
          className="input"
          value={input}
          onChange={e => setInput(e.target.value)}
          onKeyDown={handleKeyDown}
          placeholder="Ask a question..."
          rows={1}
          disabled={pending}
        />
        <button className="send" onClick={handleSend} disabled={pending || !input.trim()}>
          Send
        </button>
      </footer>
    </div>
  )
}
