import { useState } from "react"
import { ArrowDownToLine, CirclePlus, LoaderCircle, RefreshCw, Search, X } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Meter, Notice, Segmented, errorMessage, tiiny, useTiinyQuery } from "./shared"

const scopes = [["store", "스토어"], ["downloaded", "다운로드됨"], ["loaded", "로드됨"]]
const fetchStore = () => tiiny.Models("store")
const fetchDownloaded = () => tiiny.Models("downloaded")
export const fetchLoaded = () => tiiny.Models("loaded")
const fetchDownloads = () => tiiny.Models("downloads")
const modelCommands = {
  download: ["다운로드", "다운로드를 요청했습니다."],
  load: ["로드", "모델 로드를 요청했습니다."],
  unload: ["언로드", "모델 언로드를 요청했습니다."],
  delete: ["삭제", "모델 삭제를 요청했습니다."],
  cancel: ["취소", "다운로드 취소를 요청했습니다."],
}

export function Models({ active }) {
  const [scope, setScope] = useState("store")
  const [search, setSearch] = useState("")
  const [pending, setPending] = useState({})
  const [confirm, setConfirm] = useState(null)
  const [details, setDetails] = useState(null)
  const [importOpen, setImportOpen] = useState(false)
  const [feedback, setFeedback] = useState(null)
  const store = useTiinyQuery(fetchStore, active && scope === "store")
  const downloaded = useTiinyQuery(fetchDownloaded, active, 8000)
  const loaded = useTiinyQuery(fetchLoaded, active, 8000)
  const downloads = useTiinyQuery(fetchDownloads, active, 3000)
  const catalog = { store, downloaded, loaded }[scope]
  const installedByID = new Map(downloaded.data?.map((model) => [model.id, model]))
  const loadedByID = new Map(loaded.data?.map((model) => [model.id, model]))
  const downloadingIDs = new Set(downloads.data?.map((model) => model.id))
  const searchTerm = search.trim().toLocaleLowerCase()
  const models = (catalog.data ?? []).filter((model) =>
    [model.name, model.id, model.type].some((item) => item?.toLocaleLowerCase().includes(searchTerm)),
  )
  const refresh = async () => {
    await Promise.all([downloaded.refresh(), loaded.refresh(), downloads.refresh(), ...(scope === "store" ? [store.refresh()] : [])])
  }

  async function act(model, action) {
    const key = `${action}:${model.id}`
    setPending((current) => ({ ...current, [key]: true }))
    setFeedback(null)
    try {
      if (action === "cancel") await tiiny.CancelDownload(model.id)
      else await tiiny.ChangeModel(model.id, action)
      setFeedback({ text: modelCommands[action][1] })
    } catch (error) {
      setFeedback({ error: errorMessage(error) })
    } finally {
      await refresh()
      setPending((current) => {
        const next = { ...current }
        delete next[key]
        return next
      })
    }
  }

  function requestAction(model, action) {
    if (action === "delete" || action === "cancel") {
      setConfirm({ model, action })
    } else {
      void act(model, action)
    }
  }

  return (
    <>
      <div className="page-heading">
        <div><h1>모델</h1></div>
        <div className="toolbar-actions">
          <Button variant="outline" onClick={() => setImportOpen(true)}><CirclePlus data-icon="inline-start" />모델 가져오기</Button>
          <Button variant="outline" aria-label="모델 새로고침" size="icon" onClick={refresh}><RefreshCw /></Button>
        </div>
      </div>
      <div className="model-toolbar">
        <label className="search-input"><Search size={17} aria-hidden="true" /><Input aria-label="모델 검색" placeholder="모델 검색" value={search} onChange={(event) => setSearch(event.target.value)} /></label>
        <Segmented label="모델 목록" options={scopes} value={scope} onChange={setScope} />
      </div>
      {feedback?.error && <Notice>{feedback.error}</Notice>}
      {feedback?.text && <p className="operation-status" role="status">{feedback.text}</p>}
      {catalog.error && <Notice action={catalog.refresh}>{catalog.error}</Notice>}
      <section className="surface" aria-label="모델 목록">
        <div className="table-scroll">
          <table className="data-table model-table">
            <thead><tr><th>모델</th><th>유형</th><th>크기</th><th>상태</th><th>작업</th></tr></thead>
            <tbody>
              {models.map((model) => {
                const running = scope === "loaded" ? model : loadedByID.get(model.id)
                const isLoading = running?.loading
                const isLoaded = running && !isLoading
                const installed = installedByID.get(model.id)
                const isInstalled = scope === "downloaded" || running || installed
                const isDownloading = model.downloading || downloadingIDs.has(model.id)
                const actions = isLoading || isDownloading ? [] : isLoaded ? ["unload"] : isInstalled ? ["load", "delete"] : ["download"]
                const modelBusy = Object.keys(modelCommands).some((action) => pending[`${action}:${model.id}`])
                return (
                  <tr key={model.id}>
                    <td><button type="button" className="model-name" onClick={() => setDetails(model)}>{model.name}</button><small>{model.id}</small></td>
                    <td>{model.type || "—"}</td>
                    <td className="nowrap">{model.size || installed?.size || "—"}</td>
                    <td><Badge variant={isLoaded ? "secondary" : "outline"}>{isLoading ? "로드 중" : isLoaded ? "로드됨" : isDownloading ? "다운로드 중" : isInstalled ? "다운로드됨" : "미다운로드"}</Badge></td>
                    <td>
                      <div className="row-actions">
                        {actions.map((action) => (
                          <Button key={action} variant={action === "delete" ? "ghost" : "outline"} size="sm" disabled={modelBusy} onClick={() => requestAction(model, action)}>
                            {pending[`${action}:${model.id}`] ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : action === "download" && <ArrowDownToLine data-icon="inline-start" />}
                            {modelCommands[action][0]}
                          </Button>
                        ))}
                        {!actions.length && <span className="quiet">—</span>}
                      </div>
                    </td>
                  </tr>
                )
              })}
              {models.length === 0 && <tr><td className="table-empty" colSpan={5}>{catalog.loading && !catalog.data ? "모델을 불러오고 있습니다." : catalog.error ? "모델 목록을 불러올 수 없습니다." : searchTerm ? "검색과 일치하는 모델이 없습니다." : "표시할 모델이 없습니다."}</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
      <section className="surface downloads-surface" aria-labelledby="downloads-title">
        <div className="surface-heading"><h2 id="downloads-title">다운로드{downloads.data?.length ? ` (${downloads.data.length})` : ""}</h2></div>
        {downloads.error && <div className="surface-inset"><Notice action={downloads.refresh}>{downloads.error}</Notice></div>}
        {downloads.data?.map((model) => (
          <div key={model.id} className="download-row">
            <div className="download-details">
              <div><strong>{model.name}</strong><span className="quiet">{model.progress == null ? "다운로드 중" : `${Math.round(model.progress)}%`}</span></div>
              <Meter label={`${model.name} 다운로드`} value={model.progress} />
            </div>
            <Button variant="outline" size="sm" disabled={pending[`cancel:${model.id}`] || !!downloads.error || model.progress >= 100} onClick={() => requestAction(model, "cancel")}><X data-icon="inline-start" />취소</Button>
          </div>
        ))}
        {!downloads.data?.length && !downloads.error && <div className="surface-inset quiet">{downloads.loading && !downloads.data ? "다운로드 상태를 확인하고 있습니다." : "진행 중인 다운로드가 없습니다."}</div>}
      </section>

      <Dialog open={!!confirm} onOpenChange={(open) => !open && setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{confirm?.action === "cancel" ? "다운로드 취소" : "모델 삭제"}</DialogTitle>
            <DialogDescription>
              {confirm?.action === "cancel"
                ? `${confirm?.model.name} 다운로드를 취소합니다. 장치가 완료 상태로 전환하는 순간과 겹치면 다운로드한 파일이 삭제될 수 있습니다.`
                : `${confirm?.model.name}을 장치에서 삭제합니다. 다시 쓰려면 다운로드해야 합니다.`}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(null)}>돌아가기</Button>
            <Button variant="destructive" onClick={() => {
              const { model, action } = confirm
              setConfirm(null)
              void act(model, action)
            }}>{confirm?.action === "cancel" ? "다운로드 취소" : "모델 삭제"}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={!!details} onOpenChange={(open) => !open && setDetails(null)}>
        <DialogContent>
          <DialogHeader><DialogTitle>{details?.name}</DialogTitle><DialogDescription>{details?.id}</DialogDescription></DialogHeader>
          <dl className="info-list details-list">
            <div><dt>유형</dt><dd>{details?.type || "—"}</dd></div>
            <div><dt>크기</dt><dd>{details?.size || "—"}</dd></div>
          </dl>
          {details?.description && <p className="model-description">{details.description}</p>}
        </DialogContent>
      </Dialog>

      <ImportModel open={importOpen} onOpenChange={setImportOpen} onImported={async () => {
        setFeedback({ text: "모델 가져오기 요청을 처리했습니다." })
        await refresh()
      }} />
    </>
  )
}

function ImportModel({ open, onOpenChange, onImported }) {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")

  async function submit(event) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    setPending(true)
    setError("")
    try {
      await tiiny.ImportModel(form.get("url"), form.get("description"))
      onOpenChange(false)
      await onImported()
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setPending(false)
    }
  }

  function close(next) {
    if (!pending) {
      if (!next) setError("")
      onOpenChange(next)
    }
  }

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent showCloseButton={!pending}>
        <DialogHeader>
          <DialogTitle>Hugging Face 모델 가져오기</DialogTitle>
          <DialogDescription>Tiiny가 지원하는 Qwen3.5-9B, Z-Image-Turbo 계열의 safetensors 모델을 가져옵니다.</DialogDescription>
        </DialogHeader>
        <form className="field-stack" onSubmit={submit}>
          <label className="form-field"><span>모델 URL</span><Input type="url" name="url" placeholder="https://huggingface.co/조직/모델" required disabled={pending} /></label>
          <label className="form-field"><span>설명 (선택)</span><Textarea name="description" maxLength={3000} disabled={pending} /></label>
          {error && <Notice>{error}</Notice>}
          <DialogFooter>
            <Button variant="outline" onClick={() => close(false)} disabled={pending}>닫기</Button>
            <Button type="submit" disabled={pending}>{pending && <LoaderCircle data-icon="inline-start" className="animate-spin" />}{pending ? "가져오는 중" : "가져오기"}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
