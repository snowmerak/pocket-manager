import { useCallback, useEffect, useState } from "react"
import { ArrowDownToLine, Clapperboard, Image, LoaderCircle, Play, RefreshCw, Square } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Meter, Notice, errorMessage, tiiny, useTiinyQuery } from "./shared"

const videoStates = { queued: "대기 중", in_progress: "생성 중", completed: "완료", failed: "실패" }
const runningVideo = (job) => job.status === "queued" || job.status === "in_progress"
const videoURL = (id) => `/generated-video/${encodeURIComponent(id)}`
const sizeLabel = ({ width, height }) => `${width}×${height}`
const sizeValue = ({ width, height }) => `${width}x${height}`

function GenerationForm({ kind, model, active, busy, onGenerate }) {
  const [settings, setSettings] = useState({})
  const fetchOptions = useCallback(() => tiiny.MediaOptions(model, kind), [model, kind])
  const options = useTiinyQuery(fetchOptions, active && !!model)
  const video = kind === "video"
  const sizes = options.data?.sizes ?? []
  const stepOptions = options.data?.stepOptions ?? []
  const isMiniMax = options.data?.family === "minimax_h3"
  const smallestSize = sizes[0] ? sizeValue(sizes[0]) : ""
  const smallestSteps = stepOptions[0] ?? (model === "Tongyi-MAI/Z-Image-Turbo" ? 1 : "")
  // MiniMax exposes canvas and step options but no duration buckets. Its
  // shortest preset pairs the smallest reported canvas with a one-second clip.
  const resolution = settings.resolution ?? (isMiniMax ? smallestSize : "")
  const steps = settings.steps ?? (isMiniMax ? smallestSteps : "")
  const seconds = settings.seconds ?? (isMiniMax ? 1 : "")

  function change(name, value) {
    setSettings((current) => ({ ...current, [name]: value }))
  }

  function submit(event) {
    event.preventDefault()
    const prompt = new FormData(event.currentTarget).get("prompt").trim()
    if (!prompt || !model || busy) return
    const [width, height] = resolution.split("x").map(Number)
    const request = { model, prompt, width: width || 0, height: height || 0, steps: Number(steps) }
    if (video) request.seconds = Number(seconds)
    void onGenerate(request)
  }

  return (
    <form className="surface generation-form field-stack" onSubmit={submit}>
      <h2>{video ? "비디오 생성" : "이미지 생성"}</h2>
      <label className="form-field">
        <span>프롬프트</span>
        <Textarea name="prompt" rows={4} placeholder={video ? "장면과 움직임을 묘사하세요" : "만들고 싶은 이미지를 묘사하세요"} required disabled={busy || !model} />
      </label>
      <div className="generation-settings">
        <label className="form-field">
          <span>해상도</span>
          <select className="native-select" value={resolution} onChange={(event) => change("resolution", event.target.value)} disabled={busy || !sizes.length}>
            <option value="">기기 기본값</option>
            {sizes.map((size) => <option key={sizeValue(size)} value={sizeValue(size)}>{sizeLabel(size)}</option>)}
          </select>
        </label>
        {video && (
          <label className="form-field">
            <span>길이 (초)</span>
            <Input type="number" min="0.01" step="any" value={seconds} onChange={(event) => change("seconds", event.target.value)} placeholder="기기 기본값" disabled={busy || !model} />
          </label>
        )}
        <label className="form-field">
          <span>스텝</span>
          {stepOptions.length > 0 ? (
            <select className="native-select" value={steps} onChange={(event) => change("steps", event.target.value)} disabled={busy || !model}>
              <option value="">{options.data.defaultSteps ? `기기 기본값 (${options.data.defaultSteps})` : "기기 기본값"}</option>
              {stepOptions.map((step) => <option key={step} value={step}>{step}</option>)}
            </select>
          ) : (
            <Input type="number" min="1" step="1" value={steps} onChange={(event) => change("steps", event.target.value)} placeholder="기기 기본값" disabled={busy || !model} />
          )}
        </label>
      </div>
      {options.error && <p className="quiet" role="status">장치 옵션 조회가 실패했습니다. 기기 기본값으로 생성할 수 있습니다.</p>}
      <div className="toolbar-actions">
        <Button type="submit" disabled={busy || !model}>
          {busy ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : video ? <Clapperboard data-icon="inline-start" /> : <Image data-icon="inline-start" />}
          {busy ? (video ? "제출 중" : "생성 중") : (video ? "작업 제출" : "이미지 생성")}
        </Button>
        {sizes.length > 0 && (
          <Button type="button" variant="outline" disabled={busy || !model} onClick={() => setSettings({ resolution: smallestSize, steps: smallestSteps, seconds: isMiniMax ? 1 : "" })}>
            작은 설정
          </Button>
        )}
      </div>
    </form>
  )
}

export function ImageGeneration({ model, active, onBusy }) {
  const [result, setResult] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")

  async function generate(request) {
    setBusy(true)
    onBusy(true)
    setError("")
    try {
      setResult(await tiiny.GenerateImage(request))
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setBusy(false)
      onBusy(false)
    }
  }

  return (
    <section aria-label="이미지 생성" className="generation-grid">
      <GenerationForm key={model} kind="image" model={model} active={active} busy={busy} onGenerate={generate} />
      <section className="surface generation-result" aria-labelledby="generated-image-title">
        <div className="surface-heading">
          <h2 id="generated-image-title">생성 결과</h2>
          {result && <Button render={<a href={`${result}?download=1`} download="tiiny-image.png" />} nativeButton={false} variant="outline" size="sm"><ArrowDownToLine data-icon="inline-start" />PNG 저장</Button>}
        </div>
        {error && <div className="surface-inset"><Notice>{error}</Notice></div>}
        {result ? <img src={result} alt="생성된 이미지" /> : <div className="empty-state" role="status">{busy ? "Tiiny에서 이미지를 생성하고 있습니다." : "생성된 이미지가 여기에 표시됩니다."}</div>}
      </section>
    </section>
  )
}

export function VideoGeneration({ model, active, onBusy }) {
  const [submitting, setSubmitting] = useState(false)
  const [submitted, setSubmitted] = useState(null)
  const [cancel, setCancel] = useState(null)
  const [canceling, setCanceling] = useState("")
  const [playing, setPlaying] = useState(null)
  const [playbackError, setPlaybackError] = useState(false)
  const [message, setMessage] = useState("")
  const [error, setError] = useState("")
  const jobs = useTiinyQuery(tiiny.VideoJobs, active, 4000)
  const confirmed = jobs.data?.some(({ id }) => id === submitted?.id)
  const list = submitted && !confirmed ? [submitted, ...(jobs.data ?? [])] : (jobs.data ?? [])
  const selected = list.find((job) => job.id === playing?.id && job.status === "completed")

  useEffect(() => {
    if (confirmed) setSubmitted(null)
  }, [confirmed])

  async function generate(request) {
    setSubmitting(true)
    onBusy(true)
    setMessage("")
    setError("")
    try {
      const job = await tiiny.SubmitVideo(request)
      setSubmitted(job)
      setMessage("Tiiny가 영상 작업을 접수했습니다.")
    } catch (error) {
      setError(`${errorMessage(error)} 재시도 전에 작업 목록을 확인하세요.`)
    } finally {
      setSubmitting(false)
      onBusy(false)
      await jobs.refresh()
    }
  }

  async function cancelJob(job) {
    setCanceling(job.id)
    setCancel(null)
    setMessage("")
    setError("")
    try {
      await tiiny.CancelVideo(job.id)
      setSubmitted((current) => current?.id === job.id ? null : current)
      setMessage("장치에 취소 요청을 보냈습니다.")
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      await jobs.refresh()
      setCanceling("")
    }
  }

  return (
    <section aria-label="비디오 생성" className="generation-grid">
      <GenerationForm key={model} kind="video" model={model} active={active} busy={submitting} onGenerate={generate} />
      <section className="surface generation-result" aria-labelledby="video-jobs-title">
        <div className="surface-heading">
          <h2 id="video-jobs-title">영상 작업</h2>
          <Button size="icon-sm" variant="outline" aria-label="영상 작업 새로고침" onClick={jobs.refresh}><RefreshCw /></Button>
        </div>
        {jobs.error && <div className="surface-inset"><Notice action={jobs.refresh}>{jobs.error}</Notice></div>}
        {error && <div className="surface-inset"><Notice>{error}</Notice></div>}
        {message && <p className="surface-inset quiet" role="status">{message}</p>}
        {selected && (
          <div className="video-preview">
            <video key={playing.revision} controls preload="metadata" src={videoURL(selected.id)} onError={() => setPlaybackError(true)} aria-label="생성된 MP4 영상" />
            {playbackError && <Notice>영상 미리보기를 불러오지 못했습니다. MP4 저장을 시도하세요.</Notice>}
          </div>
        )}
        {list.length === 0 && !jobs.error && <div className="empty-state" role="status">{jobs.loading ? "장치의 영상 작업을 확인하고 있습니다." : "Tiiny에 등록된 영상 작업이 없습니다."}</div>}
        {list.map((job) => (
          <VideoJobRow key={job.id} job={job} canceling={canceling === job.id} onCancel={() => setCancel(job)} onPlay={() => {
            setPlaybackError(false)
            setPlaying((current) => ({ id: job.id, revision: (current?.revision ?? 0) + 1 }))
          }} />
        ))}
      </section>
      <Dialog open={cancel != null} onOpenChange={(open) => !open && setCancel(null)}>
        <DialogContent>
          <DialogHeader><DialogTitle>영상 작업 취소</DialogTitle><DialogDescription>Tiiny에서 선택한 영상 작업을 취소합니다.</DialogDescription></DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCancel(null)}>돌아가기</Button>
            <Button variant="destructive" onClick={() => cancelJob(cancel)}>작업 취소</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  )
}

function VideoJobRow({ job, canceling, onCancel, onPlay }) {
  const active = runningVideo(job)
  const elapsed = job.createdAt > 0 ? Math.max(0, Math.floor(Date.now() / 1000 - job.createdAt)) : 0
  const duration = elapsed < 60 ? `${elapsed}초` : `${Math.floor(elapsed / 60)}분 ${elapsed % 60}초`
  const seconds = job.seconds == null ? "" : `${Math.round(job.seconds * 100) / 100}초`
  const details = [job.size, seconds, job.frames ? `${job.frames}프레임` : "", job.fps ? `${job.fps}fps` : ""].filter(Boolean).join(" · ")
  return (
    <article className="video-job">
      <div className="video-job-heading">
        <strong>{job.model || job.id}</strong>
        <Badge variant={job.status === "completed" ? "secondary" : "outline"}>{videoStates[job.status] ?? job.status}</Badge>
      </div>
      {details && <p className="quiet">{details}</p>}
      {active && (
        <>
          <p className="quiet">{job.progress == null ? "진행률 응답 대기" : `${Math.round(job.progress)}%`}{job.createdAt > 0 ? ` · 접수 후 ${duration}` : ""}</p>
          <Meter label="영상 생성 진행률" value={job.progress} />
          {job.status === "in_progress" && elapsed >= 60 && !job.progress && <p className="quiet">장치에서 첫 진행률 업데이트를 기다리고 있습니다.</p>}
          <Button size="sm" variant="outline" onClick={onCancel} disabled={canceling}><Square data-icon="inline-start" />{canceling ? "취소 요청 중" : "작업 취소"}</Button>
        </>
      )}
      {job.status === "failed" && (
        <Notice>{[job.errorCode, job.errorMessage].filter(Boolean).join(" · ") || "장치가 영상 생성 실패를 보고했습니다."}</Notice>
      )}
      {job.status === "completed" && (
        <div className="toolbar-actions">
          <Button variant="outline" size="sm" onClick={onPlay}><Play data-icon="inline-start" />미리보기</Button>
          <Button render={<a href={`${videoURL(job.id)}?download=1`} download={`${job.id}.mp4`} />} nativeButton={false} variant="outline" size="sm"><ArrowDownToLine data-icon="inline-start" />MP4 저장</Button>
        </div>
      )}
    </article>
  )
}
