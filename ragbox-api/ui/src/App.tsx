import { useState, useRef, useEffect, useCallback } from 'react'
import type { KeyboardEvent, ChangeEvent } from 'react'
import { Box, Group, Title, Button, Textarea, Stack, Paper, Text, FileButton, Loader } from '@mantine/core'
import { notifications } from '@mantine/notifications'

type MessageRole = 'user' | 'assistant' | 'system'

interface Message {
  id: string
  role: MessageRole
  content: string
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
  const data = await res.json()
  return data.choices[0]?.message?.content ?? ''
}

async function ingestFile(file: File): Promise<string> {
  const form = new FormData()
  form.append('file', file)
  const res = await fetch('/ingest', { method: 'POST', body: form })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  const data = await res.json()
  return data.message
}

export default function App() {
  const [messages, setMessages] = useState<Message[]>([])
  const [input, setInput] = useState('')
  const [pending, setPending] = useState(false)
  const scrollRef = useRef<HTMLDivElement>(null)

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
      notifications.show({ color: 'red', title: 'Error', message: String(err) })
    } finally {
      setPending(false)
    }
  }, [input, pending, messages, appendMessage])

  const handleUpload = useCallback(async (file: File | null) => {
    if (!file) return

    notifications.show({ id: 'upload', loading: true, title: 'Uploading', message: file.name, autoClose: false })

    try {
      const result = await ingestFile(file)
      notifications.update({ id: 'upload', loading: false, color: 'green', title: 'Success', message: result, autoClose: 3000 })
    } catch (err) {
      notifications.update({ id: 'upload', loading: false, color: 'red', title: 'Failed', message: String(err), autoClose: 3000 })
    }
  }, [])

  const handleKeyDown = useCallback((e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      handleSend()
    }
  }, [handleSend])

  return (
    <Box h="100vh" display="flex" style={{ flexDirection: 'column' }}>
      <Group p="md" justify="space-between" style={{ borderBottom: '1px solid var(--mantine-color-dark-4)' }}>
        <Title order={4}>RAGBox</Title>
        <FileButton onChange={handleUpload} accept=".txt,.md,.json,.csv">
          {(props) => <Button variant="default" size="xs" {...props}>Upload</Button>}
        </FileButton>
      </Group>

      <Box ref={scrollRef} flex={1} p="md" style={{ overflowY: 'auto' }}>
        {messages.length === 0 ? (
          <Text c="dimmed" ta="center" mt="xl">Upload a document and ask questions</Text>
        ) : (
          <Stack gap="sm">
            {messages.map(msg => (
              <Paper
                key={msg.id}
                p="sm"
                radius="md"
                bg={msg.role === 'user' ? 'blue' : msg.role === 'assistant' ? 'dark.6' : 'transparent'}
                style={{
                  alignSelf: msg.role === 'user' ? 'flex-end' : msg.role === 'assistant' ? 'flex-start' : 'center',
                  maxWidth: '75%'
                }}
              >
                <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{msg.content}</Text>
              </Paper>
            ))}
            {pending && (
              <Group gap="xs">
                <Loader size="xs" />
                <Text size="sm" c="dimmed">Thinking...</Text>
              </Group>
            )}
          </Stack>
        )}
      </Box>

      <Group p="md" gap="sm" style={{ borderTop: '1px solid var(--mantine-color-dark-4)' }}>
        <Textarea
          flex={1}
          value={input}
          onChange={(e: ChangeEvent<HTMLTextAreaElement>) => setInput(e.target.value)}
          onKeyDown={handleKeyDown}
          placeholder="Ask a question..."
          autosize
          minRows={1}
          maxRows={4}
          disabled={pending}
        />
        <Button onClick={handleSend} disabled={pending || !input.trim()}>Send</Button>
      </Group>
    </Box>
  )
}
