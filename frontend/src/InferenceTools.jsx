import { useState } from "react"
import { Copy, Download, LoaderCircle, Plus, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Notice, errorMessage, fileDataURL, tiiny } from "./shared"

const questionTypes = { choice: "선택형", noul: "예·아니오", score: "점수형" }
const percent = new Intl.NumberFormat("ko-KR", { style: "percent", maximumFractionDigits: 1 })
const decimal = new Intl.NumberFormat("ko-KR", { maximumFractionDigits: 2 })
const audioLimit = 12 * 1024 * 1024
const audioExtensions = [".wav", ".flac", ".mp3", ".m4a", ".mp4", ".ogg", ".webm", ".mpeg", ".mpga"]
const cloneLanguages = [["", "자동"], ["Korean", "한국어"], ["English", "영어"], ["Chinese", "중국어"], ["Japanese", "일본어"]]

function nonEmptyLines(text) {
  return text.split(/\r?\n/).map((line) => line.trim()).filter(Boolean)
}

function useInferenceRequest(onBusy) {
  const [running, setRunning] = useState(false)
  const [error, setError] = useState("")
  const [result, setResult] = useState(null)

  async function run(request) {
    if (running) return
    setRunning(true)
    onBusy(true)
    setError("")
    setResult(null)
    try {
      setResult(await request())
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setRunning(false)
      onBusy(false)
    }
  }

  return { running, error, result, run }
}

function RunButton({ running, disabled, children, pending }) {
  return (
    <Button type="submit" disabled={running || disabled}>
      {running && <LoaderCircle data-icon="inline-start" className="animate-spin" />}
      {running ? pending : children}
    </Button>
  )
}

function CopyButton({ text }) {
  const [status, setStatus] = useState("")
  return (
    <div className="toolbar-actions">
      <Button size="sm" variant="outline" onClick={async () => {
        try {
          await navigator.clipboard.writeText(text)
          setStatus("복사됨")
        } catch {
          setStatus("복사하지 못했습니다.")
        }
      }}><Copy data-icon="inline-start" />복사</Button>
      {status && <span className="quiet" role="status">{status}</span>}
    </div>
  )
}

function newQuestion() {
  return { id: crypto.randomUUID(), type: "choice", instructions: "", criteria: "" }
}

export function Decision({ model, onBusy }) {
  const [state, setState] = useState("")
  const [questions, setQuestions] = useState(() => [newQuestion()])
  const { running, error, result, run } = useInferenceRequest(onBusy)

  function update(id, field, value) {
    setQuestions((current) => current.map((question) => question.id === id ? { ...question, [field]: value } : question))
  }

  function submit(event) {
    event.preventDefault()
    if (!model || !state.trim()) return
    const submitted = questions.map(({ id, type, instructions, criteria }) => [
      id, { type, instructions: instructions.trim(), criteria: type === "noul" ? [] : nonEmptyLines(criteria) },
    ])
    void run(async () => {
      const response = await tiiny.Decide({ model, state: state.trim(), questions: Object.fromEntries(submitted) })
      return submitted.map(([id, question]) => ({ id, question, answer: response.answers[id] }))
    })
  }

  return (
    <section className="generation-grid" aria-label="Decision API">
      <form className="surface generation-form inference-form" onSubmit={submit}>
        <label className="form-field">
          <span>판단할 내용</span>
          <Textarea rows={4} value={state} onChange={(event) => setState(event.target.value)} disabled={running} required />
        </label>
        {questions.map(({ id, type, instructions, criteria }, index) => (
          <fieldset key={id} className="decision-question" disabled={running}>
            <legend>질문 {index + 1}</legend>
            <label className="form-field">
              <span>질문 유형</span>
              <select className="native-select" value={type} onChange={(event) => update(id, "type", event.target.value)}>
                {Object.entries(questionTypes).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
            <label className="form-field">
              <span>판단 기준</span>
              <Input value={instructions} onChange={(event) => update(id, "instructions", event.target.value)} required />
            </label>
            {type !== "noul" && (
              <label className="form-field">
                <span>{type === "score" ? "점수 단계 (낮은 단계부터 한 줄에 하나씩)" : "선택지 (한 줄에 하나씩)"}</span>
                <Textarea rows={3} value={criteria} onChange={(event) => update(id, "criteria", event.target.value)} required />
              </label>
            )}
            {questions.length > 1 && (
              <div className="toolbar-actions">
                <Button type="button" size="sm" variant="ghost" aria-label={`질문 ${index + 1} 삭제`} onClick={() => setQuestions((current) => current.filter((question) => question.id !== id))}>
                  <Trash2 data-icon="inline-start" />질문 삭제
                </Button>
              </div>
            )}
          </fieldset>
        ))}
        <div className="toolbar-actions">
          <Button type="button" variant="outline" onClick={() => setQuestions((current) => [...current, newQuestion()])} disabled={running}>
            <Plus data-icon="inline-start" />질문 추가
          </Button>
          <RunButton running={running} disabled={!model || !state.trim()} pending="판단 중">판단 실행</RunButton>
        </div>
        {error && <Notice>{error}</Notice>}
      </form>
      <div className="surface generation-result">
        <div className="surface-heading"><h2>판단 결과</h2></div>
        {!result && <p className="surface-inset quiet" role="status">{running ? "Tiiny에 판단을 요청했습니다." : "판단을 실행하면 질문별 결과가 표시됩니다."}</p>}
        {result?.map(({ id, question, answer }) => (
          <section key={id} className="surface-inset inference-output">
            <h3 className="font-semibold">{question.instructions}</h3>
            {answer ? <DecisionAnswer answer={answer} /> : <p className="quiet">응답 없음</p>}
          </section>
        ))}
      </div>
    </section>
  )
}

function DecisionAnswer({ answer }) {
  const { type, choice, score, noul, probabilities, legend } = answer
  return (
    <>
      {type === "choice" && <p>선택 결과 <strong>{choice}</strong></p>}
      {type === "score" && score != null && <p>점수 <strong>{decimal.format(score)}</strong></p>}
      {type === "noul" && noul != null && <p>예 확률 <strong>{percent.format(noul)}</strong></p>}
      {probabilities && (
        <dl className="decision-probabilities">
          {Object.entries(probabilities).flatMap(([key, value]) => [
            <dt key={`${key}-label`}>{legend?.[key] ?? key}</dt>,
            <dd key={`${key}-value`}>{percent.format(value)}</dd>,
          ])}
        </dl>
      )}
    </>
  )
}

export function Embeddings({ model, onBusy }) {
  const [text, setText] = useState("")
  const { running, error, result, run } = useInferenceRequest(onBusy)
  return (
    <section className="generation-grid" aria-label="임베딩">
      <form className="surface generation-form inference-form" onSubmit={(event) => {
        event.preventDefault()
        if (model && text.trim()) void run(() => tiiny.Embed(model, nonEmptyLines(text)))
      }}>
        <label className="form-field">
          <span>텍스트 (한 줄에 하나씩)</span>
          <Textarea rows={7} value={text} onChange={(event) => setText(event.target.value)} disabled={running} required />
        </label>
        <RunButton running={running} disabled={!model || !text.trim()} pending="변환 중">임베딩 생성</RunButton>
        {error && <Notice>{error}</Notice>}
      </form>
      <div className="surface generation-result">
        <div className="surface-heading"><h2>임베딩 벡터</h2></div>
        {!result && <p className="surface-inset quiet" role="status">{running ? "텍스트를 벡터로 변환하고 있습니다." : "생성된 벡터가 여기에 표시됩니다."}</p>}
        {result && (
          <div className="surface-inset inference-output">
            <p>{result.data.length}개 벡터 · {result.data[0].embedding.length}차원{result.totalTokens > 0 && ` · ${result.totalTokens}토큰`}</p>
            <CopyButton text={JSON.stringify(result.data.map(({ embedding }) => embedding))} />
            <pre className="inference-vector" aria-label="임베딩 벡터 JSON">{JSON.stringify(result.data.map(({ embedding }) => embedding), null, 2)}</pre>
          </div>
        )}
      </div>
    </section>
  )
}

export function SpeechInference({ kind, model, onBusy }) {
  const clone = kind === "voice"
  const [file, setFile] = useState(null)
  const [fileError, setFileError] = useState("")
  const [referenceText, setReferenceText] = useState("")
  const [text, setText] = useState("")
  const [language, setLanguage] = useState("")
  const { running, error, result, run } = useInferenceRequest(onBusy)
  const extensions = clone ? [".wav"] : audioExtensions
  const canSubmit = Boolean(model && file && (!clone || text.trim() && referenceText.trim()))

  function selectFile(event) {
    const next = event.target.files[0]
    setFile(null)
    setFileError("")
    if (!next) return
    const extension = next.name.slice(next.name.lastIndexOf(".")).toLowerCase()
    if (!extensions.includes(extension) || !next.size || next.size > audioLimit) {
      event.target.value = ""
      setFileError(clone ? "12MB 이하의 WAV 파일을 선택하세요." : "12MB 이하의 지원 오디오 파일을 선택하세요.")
      return
    }
    setFile(next)
  }

  function submit(event) {
    event.preventDefault()
    if (!canSubmit) return
    void run(async () => {
      const audio = await fileDataURL(file)
      if (clone) return tiiny.CloneVoice({ model, text, language, reference: audio, referenceText })
      return tiiny.Transcribe({ model, filename: file.name, audio })
    })
  }

  return (
    <section className="generation-grid" aria-label={clone ? "음성 복제" : "ASR"}>
      <form className="surface generation-form inference-form" onSubmit={submit}>
        <label className="form-field">
          <span>{clone ? "참조 음성 파일" : "인식할 오디오 파일"}</span>
          <Input type="file" accept={extensions.join(",")} onChange={selectFile} disabled={running} />
          <span className="quiet">{clone ? "WAV · 최대 12MB" : "WAV, FLAC, MP3, M4A, MP4, OGG, WebM, MPEG · 최대 12MB"}</span>
        </label>
        {clone && (
          <>
            <label className="form-field">
              <span>참조 음성의 대본</span>
              <Textarea rows={3} value={referenceText} onChange={(event) => setReferenceText(event.target.value)} disabled={running} required />
            </label>
            <label className="form-field">
              <span>생성할 문장</span>
              <Textarea rows={4} value={text} onChange={(event) => setText(event.target.value)} disabled={running} required />
            </label>
            <label className="form-field">
              <span>출력 언어</span>
              <select className="native-select" value={language} onChange={(event) => setLanguage(event.target.value)} disabled={running}>
                {cloneLanguages.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
          </>
        )}
        <RunButton running={running} disabled={!canSubmit} pending={clone ? "생성 중" : "음성 인식 중"}>{clone ? "복제 음성 생성" : "음성 인식 실행"}</RunButton>
        {(fileError || error) && <Notice>{fileError || error}</Notice>}
      </form>
      <div className="surface generation-result">
        <div className="surface-heading"><h2>{clone ? "생성된 음성" : "인식 결과"}</h2></div>
        {result === null && (
          <p className="surface-inset quiet" role="status">{running ? "Tiiny가 오디오를 처리하고 있습니다." : clone ? "생성된 음성을 재생하거나 WAV로 저장할 수 있습니다." : "인식된 텍스트가 여기에 표시됩니다."}</p>
        )}
        {result !== null && (
          <div className="surface-inset inference-output">
            {clone ? (
              <>
                <audio aria-label="복제 음성" controls src={result} />
                <div className="toolbar-actions">
                  <Button variant="outline" size="sm" nativeButton={false} render={<a href={`${result}?download=1`} download="tiiny-voice.wav" />}>
                    <Download data-icon="inline-start" />WAV 저장
                  </Button>
                </div>
              </>
            ) : result ? (
              <>
                <pre className="inference-text">{result}</pre>
                <CopyButton text={result} />
              </>
            ) : <p className="quiet">인식된 음성이 없습니다.</p>}
          </div>
        )}
      </div>
    </section>
  )
}
