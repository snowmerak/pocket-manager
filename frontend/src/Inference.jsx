import { useEffect, useRef, useState } from "react"
import { Events } from "@wailsio/runtime"
import { Image, LoaderCircle, MessageSquare, RefreshCw, ScanText, Send, Square, Trash2, Upload } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import { InferenceGuide } from "./InferenceGuide"
import { Decision, Embeddings, SpeechInference, TextToSpeech } from "./InferenceTools"
import { ImageGeneration, VideoGeneration } from "./MediaGeneration"
import { fetchLoaded } from "./Models"
import { Notice, Segmented, errorMessage, fileDataURL, isChatModel, tiiny, useTiinyQuery } from "./shared"
import { t } from "./i18n"

const modes = [
  ["chat", "채팅"], ["ocr", "OCR"], ["image", "이미지 생성"], ["video", "비디오 생성"],
  ["decision", "Decision"], ["embedding", "임베딩"], ["tts", "TTS"], ["voice", "음성 복제"], ["asr", "ASR"],
]
const modelLabels = {
  chat: "텍스트 생성", ocr: "OCR", image: "이미지 생성", video: "비디오 생성",
  decision: "텍스트 분류 (Jev)", embedding: "임베딩", tts: "음성 합성 (TTS)", voice: "Qwen3-TTS Base", asr: "음성 인식 (ASR)",
}
const ocrModes = [["text", "문자 인식"], ["layout", "문서 레이아웃"]]
const imageTypes = ["image/png", "image/jpeg", "image/webp"]
const qwenVoiceClone = /^qwen\/qwen3-tts-.+-base$/i

function eligible(model, mode) {
  const type = model.type?.toLowerCase().replace(/[_-]/g, " ") ?? ""
  switch (mode) {
    case "image": return /text to image|image generation/.test(type)
    case "video": return /to video|video generation/.test(type)
    case "ocr": return !type || /ocr|layout|text recognition/.test(type) || /ocr|layout/.test(model.id.toLowerCase())
    case "decision": return /classification|decision/.test(type) || /^vllm-sr\/d3-/i.test(model.id)
    case "embedding": return /embedding|feature extraction/.test(type) || /embedding/i.test(model.id)
    case "tts": return /text to speech|speech synthesis|\btts\b/.test(type) && !qwenVoiceClone.test(model.id)
    case "voice": return qwenVoiceClone.test(model.id)
    case "asr": return /\basr\b|(?:audio|speech) to text|transcription/.test(type) || /\basr\b/i.test(model.id)
    default: return isChatModel(model)
  }
}

export function Inference({ active, address }) {
  const [mode, setMode] = useState("chat")
  const [selected, setSelected] = useState({})
  const [busy, setBusy] = useState(false)
  const loaded = useTiinyQuery(fetchLoaded, active, 8000)
  const compatible = (loaded.data ?? []).filter((model) => eligible(model, mode))
  const choices = compatible.filter((model) => !model.loading)
  const waitingForModel = compatible.some((model) => model.loading)
  const model = choices.find(({ id }) => id === selected[mode])?.id ?? choices[0]?.id ?? ""
  const modelForMode = (kind) => {
    if (kind === mode) return model
    const candidates = (loaded.data ?? []).filter((model) => !model.loading && eligible(model, kind))
    return candidates.find(({ id }) => id === selected[kind])?.id ?? candidates[0]?.id ?? ""
  }

  return (
    <>
      <div className="page-heading">
        <div><h1>{t("추론")}</h1></div>
        <div className="toolbar-actions">
          <InferenceGuide address={address} mode={mode} modeLabel={modes.find(([id]) => id === mode)[1]} model={model} />
          <Button variant="outline" onClick={loaded.refresh}><RefreshCw data-icon="inline-start" />{t("모델 새로고침")}</Button>
        </div>
      </div>
      {loaded.error && <Notice action={loaded.refresh}>{loaded.error}</Notice>}
      <div className="inference-toolbar">
        <label className="inline-field">
          <span>{t("모델")}</span>
          <select className="native-select" value={model} onChange={(event) => setSelected((current) => ({ ...current, [mode]: event.target.value }))} disabled={busy || !choices.length}>
            {!choices.length && <option value="">{loaded.loading && !loaded.data ? t("모델을 불러오는 중") : waitingForModel ? t("모델 로드 중") : t("로드된 지원 모델 없음")}</option>}
            {choices.map(({ id, name }) => <option key={id} value={id}>{name === id ? id : `${name} · ${id}`}</option>)}
          </select>
        </label>
        <Segmented label={t("추론 방식")} options={modes} value={mode} onChange={setMode} disabled={busy} />
      </div>
      {!model && !loaded.loading && !loaded.error && <p className="quiet inference-help">{waitingForModel ? t("로드가 끝나면 모델을 선택할 수 있습니다.") : t("모델 화면에서 {0} 모델을 로드하세요.", t(modelLabels[mode]))}</p>}
      <div className="inference-chat" hidden={mode !== "chat"}><Chat model={mode === "chat" ? model : ""} onBusy={setBusy} /></div>
      <div hidden={mode !== "ocr"}><OCR model={mode === "ocr" ? model : ""} onBusy={setBusy} /></div>
      <div hidden={mode !== "image"}><ImageGeneration model={modelForMode("image")} active={active && mode === "image"} onBusy={setBusy} /></div>
      <div hidden={mode !== "video"}><VideoGeneration model={modelForMode("video")} active={active && mode === "video"} onBusy={setBusy} /></div>
      <div hidden={mode !== "decision"}><Decision model={modelForMode("decision")} onBusy={setBusy} /></div>
      <div hidden={mode !== "embedding"}><Embeddings model={modelForMode("embedding")} onBusy={setBusy} /></div>
      <div hidden={mode !== "tts"}><TextToSpeech model={modelForMode("tts")} active={active && mode === "tts"} onBusy={setBusy} /></div>
      <div hidden={mode !== "voice"}><SpeechInference kind="voice" model={modelForMode("voice")} onBusy={setBusy} /></div>
      <div hidden={mode !== "asr"}><SpeechInference kind="asr" model={modelForMode("asr")} onBusy={setBusy} /></div>
    </>
  )
}

function Chat({ model, onBusy }) {
  const [messages, setMessages] = useState([])
  const [draft, setDraft] = useState("")
  const [running, setRunning] = useState(false)
  const [error, setError] = useState("")
  const [status, setStatus] = useState("")
  const requestID = useRef("")
  const transcript = useRef(null)

  useEffect(() => Events.On("tiiny:chat-delta", ({ data }) => {
    if (!requestID.current || data?.id !== requestID.current) return
    setMessages((current) => {
      const last = current.at(-1)
      if (last?.role !== "assistant") return current
      return [...current.slice(0, -1), { ...last, content: last.content + data.text }]
    })
  }), [])

  useEffect(() => {
    if (transcript.current) transcript.current.scrollTop = transcript.current.scrollHeight
  }, [messages])

  async function submit(event) {
    event.preventDefault()
    const content = draft.trim()
    if (!content || !model || requestID.current) return
    const history = [...messages.filter((message) => message.content), { role: "user", content }]
    const id = crypto.randomUUID()
    requestID.current = id
    setDraft("")
    setError("")
    setStatus("")
    setRunning(true)
    onBusy(true)
    setMessages([...history, { role: "assistant", content: "" }])
    try {
      const result = await tiiny.Chat(id, model, history)
      setMessages(result.text ? [...history, { role: "assistant", content: result.text }] : history)
      if (result.stopped) setStatus("응답 수신을 중지했습니다.")
      else if (!result.text) setStatus("모델이 텍스트를 반환하지 않았습니다.")
    } catch (error) {
      setError(errorMessage(error))
      setMessages((current) => current.filter((message) => message.content))
    } finally {
      requestID.current = ""
      setRunning(false)
      onBusy(false)
    }
  }

  async function stop() {
    try {
      await tiiny.StopChat(requestID.current)
    } catch (error) {
      setError(errorMessage(error))
    }
  }

  return (
    <section className="chat-workspace" aria-label={t("채팅")}>
      <div className="surface transcript" ref={transcript} aria-label={t("대화 기록")}>
        {!messages.length ? (
          <div className="empty-state chat-empty">
            <MessageSquare size={26} aria-hidden="true" />
            <p>{t("모델에 보낼 메시지를 입력하세요.")}</p>
          </div>
        ) : (
          <ol className="message-list">
            {messages.map(({ role, content }, index) => (
              <li className={`message message-${role}`} key={index}>
                <span className="message-avatar" aria-hidden="true">{role === "user" ? t("나") : "T"}</span>
                <div className="message-body">
                  <div className="message-name">{role === "user" ? t("나") : "Tiiny"}</div>
                  <div className="message-content">{content || (running && <span className="quiet">{t("응답을 기다리는 중…")}</span>)}</div>
                </div>
              </li>
            ))}
          </ol>
        )}
      </div>
      {error && <Notice>{error}</Notice>}
      {status && <p className="quiet" role="status">{t(status)}</p>}
      <form className="composer" onSubmit={submit}>
        <Textarea value={draft} onChange={(event) => setDraft(event.target.value)} aria-label={t("메시지")} placeholder={t("메시지를 입력하세요")} rows={2} disabled={!model || running} onKeyDown={(event) => {
          if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && !event.nativeEvent.isComposing) {
            event.preventDefault()
            event.currentTarget.form.requestSubmit()
          }
        }} />
        <div className="composer-actions">
          <Button aria-label={t("대화 지우기")} variant="ghost" size="icon" disabled={running || !messages.length} onClick={() => {
            setMessages([])
            setError("")
            setStatus("")
          }}><Trash2 /></Button>
          {running ? (
            <Button variant="outline" onClick={stop}><Square data-icon="inline-start" />{t("수신 중지")}</Button>
          ) : (
            <Button type="submit" disabled={!model || !draft.trim()}><Send data-icon="inline-start" />{t("전송")}</Button>
          )}
        </div>
      </form>
    </section>
  )
}

function OCR({ model, onBusy }) {
  const [file, setFile] = useState(null)
  const [preview, setPreview] = useState("")
  const [mode, setMode] = useState("text")
  const [result, setResult] = useState(null)
  const [dimensions, setDimensions] = useState(null)
  const [running, setRunning] = useState(false)
  const [selected, setSelected] = useState(-1)
  const [error, setError] = useState("")
  const input = useRef(null)

  useEffect(() => {
    if (!file) {
      setPreview("")
      return
    }
    const url = URL.createObjectURL(file)
    setPreview(url)
    return () => URL.revokeObjectURL(url)
  }, [file])

  function choose(next) {
    if (!next || running) return
    if (!imageTypes.includes(next.type) || next.size > 12 * 1024 * 1024) {
      setError("12MB 이하의 PNG, JPEG 또는 WebP 이미지를 선택하세요.")
      return
    }
    setFile(next)
    setDimensions(null)
    setSelected(-1)
    setResult(null)
    setError("")
  }

  async function execute() {
    if (!model || !file || running) return
    setRunning(true)
    onBusy(true)
    setError("")
    setResult(null)
    setSelected(-1)
    try {
      setResult(await tiiny.OCR(model, await fileDataURL(file), mode === "layout"))
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setRunning(false)
      onBusy(false)
    }
  }

  const width = result?.width || dimensions?.width
  const height = result?.height || dimensions?.height
  return (
    <section aria-label="OCR">
      <div className="ocr-toolbar">
        <Segmented label={t("OCR 모드")} options={ocrModes} value={mode} onChange={(value) => {
          setMode(value)
          setSelected(-1)
          setResult(null)
        }} disabled={running} />
        <input ref={input} type="file" accept={imageTypes.join(",")} className="sr-only" tabIndex={-1} aria-label={t("OCR 이미지 파일")} onChange={(event) => {
          choose(event.target.files[0])
          event.target.value = ""
        }} />
        <div className="toolbar-actions">
          {file && <Button variant="outline" onClick={() => input.current.click()} disabled={running}><Upload data-icon="inline-start" />{t("이미지 바꾸기")}</Button>}
          <Button onClick={execute} disabled={!model || !file || running}>
            {running ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : <ScanText data-icon="inline-start" />}
            {running ? t("분석 중") : t("실행")}
          </Button>
        </div>
      </div>
      {error && <Notice>{error}</Notice>}
      {!file ? (
        <button type="button" className="surface empty-state ocr-drop" onClick={() => input.current.click()} onDragOver={(event) => event.preventDefault()} onDrop={(event) => {
          event.preventDefault()
          choose(event.dataTransfer.files[0])
        }}>
          <Image size={28} aria-hidden="true" />
          <strong>{t("이미지 선택 또는 끌어 놓기")}</strong>
          <span>{t("PNG, JPEG, WebP · 최대 12MB")}</span>
        </button>
      ) : (
        <div className="ocr-grid">
          <section className="surface ocr-preview">
            <div className="surface-heading"><h2>{file.name}</h2></div>
            <div className="image-frame">
              {preview && <img src={preview} alt={t("OCR 원본")} onLoad={(event) => setDimensions({ width: event.currentTarget.naturalWidth, height: event.currentTarget.naturalHeight })} />}
              {width && height && result?.boxes.map(({ bounds, label }, index) => {
                const [left, top, right, bottom] = bounds
                return <button type="button" key={index} className="ocr-box" aria-label={label || t("영역 {0}", index + 1)} aria-pressed={selected === index} title={label} onClick={() => setSelected(index)} style={{
                  left: `${left / width * 100}%`, top: `${top / height * 100}%`,
                  width: `${(right - left) / width * 100}%`, height: `${(bottom - top) / height * 100}%`,
                }} />
              })}
            </div>
          </section>
          <section className="surface ocr-results" aria-labelledby="ocr-title">
            <div className="surface-heading"><h2 id="ocr-title">{t("분석 결과")}</h2></div>
            {!result && <div className="surface-inset quiet">{running ? t("Tiiny에서 이미지를 분석하고 있습니다.") : t("실행하면 텍스트와 인식 영역이 표시됩니다.")}</div>}
            {result?.text && <pre className="ocr-text">{result.text}</pre>}
            {result && !result.boxes.length && !result.text && <div className="surface-inset quiet">{t("인식된 영역이 없습니다.")}</div>}
            {result?.boxes.map(({ label, score }, index) => (
              <button type="button" className="ocr-result-row" aria-pressed={selected === index} key={index} onClick={() => setSelected(index)}>
                <span>{label || t("영역 {0}", index + 1)}</span>{score != null && <span className="quiet">{Math.round(score * 100)}%</span>}
              </button>
            ))}
          </section>
        </div>
      )}
    </section>
  )
}
