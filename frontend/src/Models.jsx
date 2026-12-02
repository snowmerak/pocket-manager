import { useState } from "react"
import { Popover } from "@base-ui/react/popover"
import { ArrowDownToLine, ChevronDown, CirclePlus, LoaderCircle, Play, RefreshCw, Search, Trash2, X } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Meter, Notice, Segmented, errorMessage, formatStorageSize, tiiny, useTiinyQuery } from "./shared"
import { localFormatter, t } from "./i18n"

const scopes = [["store", "스토어"], ["downloads", "다운로드"], ["downloaded", "다운로드됨"], ["loaded", "로드됨"]]
const fetchStore = () => tiiny.Models("store")
export const fetchDownloaded = () => tiiny.Models("downloaded")
const fetchModelStorage = () => tiiny.ModelStorage()
export const fetchLoaded = () => tiiny.Models("loaded")
const fetchDownloads = () => tiiny.Models("downloads")
const downloadStateLabels = {
  queued: "대기 중",
  downloading: "다운로드 중",
  finalizing: "완료 처리 중",
  paused: "일시 정지",
  failed: "실패",
}
const cancellableStates = new Set(["queued", "downloading", "paused"])
const downloadRecoveryActions = { paused: "resume", failed: "retry" }
const modelCommands = {
  download: ["다운로드", "다운로드를 요청했습니다."],
  resume: ["이어받기", "다운로드 이어받기를 요청했습니다."],
  retry: ["다시 시도", "다운로드를 다시 요청했습니다."],
  load: ["로드", "모델 로드를 요청했습니다."],
  unload: ["언로드", "모델 언로드를 요청했습니다."],
  delete: ["삭제", "모델 삭제를 요청했습니다."],
  cancel: ["취소", "다운로드 취소를 요청했습니다."],
}

export function Models({ active }) {
  const [scope, setScope] = useState("store")
  const [search, setSearch] = useState("")
  const [typeFilters, setTypeFilters] = useState({})
  const [pending, setPending] = useState({})
  const [confirm, setConfirm] = useState(null)
  const [details, setDetails] = useState(null)
  const [importOpen, setImportOpen] = useState(false)
  const [feedback, setFeedback] = useState(null)
  const store = useTiinyQuery(fetchStore, active && scope === "store")
  const downloaded = useTiinyQuery(fetchDownloaded, active, 8000)
  const modelStorage = useTiinyQuery(fetchModelStorage, active && scope === "downloaded")
  const loaded = useTiinyQuery(fetchLoaded, active, 8000)
  const downloads = useTiinyQuery(fetchDownloads, active, 3000)
  const catalog = { store, downloads, downloaded, loaded }[scope]
  const installedByID = new Map(downloaded.data?.map((model) => [model.id, model]))
  const loadedByID = new Map(loaded.data?.map((model) => [model.id, model]))
  const downloadsByID = new Map(downloads.data?.map((model) => [model.id, model]))
  const storageByID = new Map(modelStorage.data?.map((entry) => [entry.modelId, entry]))
  const catalogModels = catalog.data ?? []
  const selectedTypes = typeFilters[scope] ?? []
  const typeOptions = [...new Set([...selectedTypes, ...catalogModels.map(({ type }) => type || "")])]
    .sort((left, right) => left.localeCompare(right))
  const searchTerm = search.trim().toLocaleLowerCase()
  const hasFilters = Boolean(searchTerm || selectedTypes.length)
  const models = catalogModels.filter((model) =>
    (selectedTypes.length === 0 || selectedTypes.includes(model.type || "")) &&
    [model.name, model.id, model.type, t(model.type)].some((item) => item?.toLocaleLowerCase().includes(searchTerm)),
  )
  const refresh = async () => {
    await Promise.all([
      downloaded.refresh(), loaded.refresh(), downloads.refresh(),
      ...(scope === "store" ? [store.refresh()] : []),
      ...(scope === "downloaded" ? [modelStorage.refresh()] : []),
    ])
  }

  function modelBusy(id) {
    return Object.keys(modelCommands).some((action) => pending[`${action}:${id}`])
  }

  function canCancel(id) {
    const task = downloadsByID.get(id)
    return !downloads.error && !modelBusy(id) && cancellableStates.has(task?.downloadState) &&
      (task.progress == null || task.progress < 100)
  }

  function deleteBlockedReason(id) {
    if (loadedByID.has(id)) return "로드된 모델은 먼저 언로드하세요."
    if (downloadsByID.get(id)?.downloading) return "다운로드가 끝난 뒤 삭제할 수 있습니다."
    if (!loaded.data || loaded.error) return "모델 로드 상태를 확인하고 있습니다."
    return ""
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

  const deleteStorage = confirm?.action === "delete" ? storageByID.get(confirm.model.id) : null

  return (
    <>
      <div className="page-heading">
        <div><h1>{t("모델")}</h1></div>
        <div className="toolbar-actions">
          <Button variant="outline" onClick={() => setImportOpen(true)}><CirclePlus data-icon="inline-start" />{t("모델 가져오기")}</Button>
          <Button variant="outline" aria-label={t("모델 새로고침")} size="icon" onClick={refresh}><RefreshCw /></Button>
        </div>
      </div>
      <div className="model-toolbar">
        <div className="model-filters">
          <label className="search-input"><Search size={17} aria-hidden="true" /><Input aria-label={t("모델 검색")} placeholder={t("모델 검색")} value={search} onChange={(event) => setSearch(event.target.value)} /></label>
          {scope !== "loaded" && typeOptions.length > 0 && (
            <ModelTypeFilter key={scope} options={typeOptions} selected={selectedTypes}
              onChange={(types) => setTypeFilters((current) => ({ ...current, [scope]: types }))} />
          )}
        </div>
        <Segmented label={t("모델 목록")} options={scopes.map(([id, label]) => [
          id, id === "downloads" && downloads.data?.length ? `${t(label)} (${downloads.data.length})` : label,
        ])} value={scope} onChange={setScope} />
      </div>
      {feedback?.error && <Notice>{feedback.error}</Notice>}
      {feedback?.text && <p className="operation-status" role="status">{t(feedback.text)}</p>}
      {catalog.error && <Notice action={catalog.refresh}>{catalog.error}</Notice>}
      {scope === "downloaded" && modelStorage.error && <Notice action={modelStorage.refresh}>{t("모델 설치 용량을 불러오지 못했습니다.")}</Notice>}
      {scope === "downloads" ? (
        <DownloadList models={models} query={downloads} hasFilters={hasFilters} canCancel={canCancel}
          modelBusy={modelBusy} onAction={requestAction} />
      ) : <section className="surface" aria-label={t("모델 목록")}>
        <div className="table-scroll">
          <table className="data-table model-table">
            <thead><tr><th>{t("모델")}</th><th>{t("유형")}</th><th>{scope === "downloaded" ? t("설치 용량") : t("크기")}</th><th>{t("상태")}</th><th>{t("작업")}</th></tr></thead>
            <tbody>
              {models.map((model) => {
                const running = scope === "loaded" ? model : loadedByID.get(model.id)
                const isLoading = running?.loading
                const isLoaded = running && !isLoading
                const installed = installedByID.get(model.id)
                const isInstalled = scope === "downloaded" || running || installed
                const task = downloadsByID.get(model.id)
                const isDownloading = model.downloading || task?.downloading
                const recover = downloadRecoveryActions[task?.downloadState]
                const actions = isLoading || isDownloading ? [] : isLoaded ? ["unload"] : isInstalled ? ["load"] : [recover || "download"]
                const deleteReason = scope === "downloaded" ? t(deleteBlockedReason(model.id)) : ""
                const size = scope === "downloaded" ? formatStorageSize(storageByID.get(model.id)?.bytes) : model.size || installed?.size || "—"
                return (
                  <tr key={model.id}>
                    <td><button type="button" className="model-name" onClick={() => setDetails(model)}>{model.name}</button><small>{model.id}</small></td>
                    <td>{t(model.type) || "—"}</td>
                    <td className="nowrap">{size}</td>
                    <td><Badge variant={isLoaded ? "secondary" : "outline"}>{isLoading ? t("로드 중") : isLoaded ? t("로드됨") : isInstalled ? t("다운로드됨") : t(downloadStateLabels[task?.downloadState || model.downloadState] || "미다운로드")}</Badge></td>
                    <td>
                      <div className="row-actions">
                        {actions.map((action) => (
                          <Button key={action} variant="outline" size="sm" disabled={modelBusy(model.id) || (action === recover && !!downloads.error)} onClick={() => requestAction(model, action)}>
                            {pending[`${action}:${model.id}`] ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : action === "download" && <ArrowDownToLine data-icon="inline-start" />}
                            {t(modelCommands[action][0])}
                          </Button>
                        ))}
                        {scope === "downloaded" ? (
                          <span title={deleteReason || undefined}>
                            <Button variant="ghost" size="sm" disabled={Boolean(deleteReason) || modelBusy(model.id)}
                              aria-label={t("{0} 삭제{1}", model.name, deleteReason ? `. ${deleteReason}` : "")} onClick={() => requestAction(model, "delete")}>
                              {pending[`delete:${model.id}`] ? <LoaderCircle data-icon="inline-start" className="animate-spin" /> : <Trash2 data-icon="inline-start" />}{t("삭제")}</Button>
                          </span>
                        ) : !actions.length && <span className="quiet">—</span>}
                      </div>
                    </td>
                  </tr>
                )
              })}
              {models.length === 0 && <tr><td className="table-empty" colSpan={5}>{catalog.loading && !catalog.data ? t("모델을 불러오고 있습니다.") : catalog.error ? t("모델 목록을 불러올 수 없습니다.") : hasFilters ? t("조건에 맞는 모델이 없습니다.") : t("표시할 모델이 없습니다.")}</td></tr>}
            </tbody>
          </table>
        </div>
      </section>}
      <Dialog open={!!confirm} onOpenChange={(open) => !open && setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{confirm?.action === "cancel" ? t("다운로드 취소") : t("모델 삭제")}</DialogTitle>
            <DialogDescription>
              {confirm?.action === "cancel"
                ? t("{0} 다운로드를 취소하고 받은 부분 파일을 지웁니다.", confirm?.model.name)
                : t("{0}을 장치에서 삭제합니다. 다시 쓰려면 다운로드해야 합니다.", confirm?.model.name)}
            </DialogDescription>
          </DialogHeader>
          {confirm?.action === "delete" && (
            <dl className="info-list details-list">
              <div><dt>{t("모델 ID")}</dt><dd>{confirm.model.id}</dd></div>
              {deleteStorage && <div><dt>{t("설치 용량")}</dt><dd>{formatStorageSize(deleteStorage.bytes)}</dd></div>}
              {deleteStorage?.uniqueBytes != null && deleteStorage.uniqueBytes !== deleteStorage.bytes && (
                <div><dt>{t("모델 전용 공간")}</dt><dd>{formatStorageSize(deleteStorage.uniqueBytes)}</dd></div>
              )}
            </dl>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(null)}>{t("돌아가기")}</Button>
            <Button variant="destructive" disabled={confirm?.action === "cancel" ? !canCancel(confirm.model.id)
              : confirm?.action === "delete" && (Boolean(deleteBlockedReason(confirm.model.id)) || modelBusy(confirm.model.id))} onClick={() => {
              const { model, action } = confirm
              setConfirm(null)
              void act(model, action)
            }}>{confirm?.action === "cancel" ? t("다운로드 취소") : t("모델 삭제")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={!!details} onOpenChange={(open) => !open && setDetails(null)}>
        <DialogContent className="model-details-dialog">
          <DialogHeader className="model-details-header">
            <DialogTitle>{details?.name}</DialogTitle>
            <DialogDescription>{details?.id}</DialogDescription>
          </DialogHeader>
          <div className="model-details-body" role="region" aria-label={details?.name} tabIndex={0}>
            <dl className="info-list details-list">
              <div><dt>{t("유형")}</dt><dd>{t(details?.type) || "—"}</dd></div>
              <div><dt>{t("크기")}</dt><dd>{details?.size || "—"}</dd></div>
            </dl>
            {details?.description && <p className="model-description">{details.description}</p>}
          </div>
        </DialogContent>
      </Dialog>

      <ImportModel open={importOpen} onOpenChange={setImportOpen} onImported={async () => {
        setFeedback({ text: "모델 가져오기 요청을 처리했습니다." })
        await refresh()
      }} />
    </>
  )
}

function ModelTypeFilter({ options, selected, onChange }) {
  return (
    <Popover.Root>
      <Popover.Trigger render={<Button variant="outline" />}>
        {selected.length ? t("유형 {0}개", selected.length) : t("전체 유형")}
        <ChevronDown data-icon="inline-end" aria-hidden="true" />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner align="start" sideOffset={6} className="model-type-positioner">
          <Popover.Popup className="model-type-popup">
            <div className="model-type-heading">
              <Popover.Title>{t("모델 유형")}</Popover.Title>
              <Button variant="ghost" size="sm" disabled={!selected.length} onClick={() => onChange([])}>{t("선택 해제")}</Button>
            </div>
            <div className="model-type-options">
              {options.map((type) => (
                <label className="model-type-option" key={type}>
                  <input type="checkbox" checked={selected.includes(type)} onChange={(event) => {
                    onChange(event.target.checked ? [...selected, type] : selected.filter((value) => value !== type))
                  }} />
                  <span>{t(type || "유형 미지정")}</span>
                </label>
              ))}
            </div>
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  )
}

function DownloadList({ models, query, hasFilters, canCancel, modelBusy, onAction }) {
  const progressFormat = localFormatter(Intl.NumberFormat, { style: "percent", maximumFractionDigits: 2 })
  const emptyMessage = query.error ? "다운로드 목록을 불러올 수 없습니다."
    : !query.data ? "다운로드 상태를 확인하고 있습니다."
      : hasFilters ? "조건에 맞는 다운로드가 없습니다." : "진행 중이거나 중단된 다운로드가 없습니다."

  return (
    <section className="surface" aria-label={t("다운로드 작업")}>
      <div className="table-scroll">
        <table className="data-table download-table">
          <thead><tr><th>{t("모델")}</th><th>{t("유형")}</th><th>{t("상태")}</th><th>{t("진행률")}</th><th>{t("작업")}</th></tr></thead>
          <tbody>
            {models.map((model) => {
              const recover = downloadRecoveryActions[model.downloadState]
              const cancellable = cancellableStates.has(model.downloadState)
              return <tr key={model.id}>
                <td><strong>{model.name}</strong><small>{model.id}</small></td>
                <td>{t(model.type) || "—"}</td>
                <td><Badge variant={model.downloading ? "secondary" : "outline"}>{t(downloadStateLabels[model.downloadState])}</Badge></td>
                <td>
                  <div className="download-progress">
                    <span>{model.progress == null ? "—" : progressFormat.format(model.progress / 100)}</span>
                    <Meter label={t("{0} 다운로드", model.name)} value={model.progress} />
                  </div>
                </td>
                <td>
                  {recover || cancellable ? <div className="row-actions">
                    {recover && <Button variant="outline" size="sm" aria-label={t("{0}: {1}", model.name, t(modelCommands[recover][0]))}
                      disabled={!!query.error || modelBusy(model.id)} onClick={() => onAction(model, recover)}>
                      {(recover === "resume" ? <Play data-icon="inline-start" /> : <RefreshCw data-icon="inline-start" />)}
                      {t(modelCommands[recover][0])}
                    </Button>}
                    {cancellable && <Button variant="outline" size="sm" aria-label={t("{0} 다운로드 취소", model.name)} disabled={!canCancel(model.id)} onClick={() => onAction(model, "cancel")}>
                      <X data-icon="inline-start" />{t("취소")}</Button>}
                  </div> : <span className="quiet">—</span>}
                </td>
              </tr>
            })}
            {!models.length && <tr><td colSpan={5} className="table-empty">{t(emptyMessage)}</td></tr>}
          </tbody>
        </table>
      </div>
    </section>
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
          <DialogTitle>{t("Hugging Face 모델 가져오기")}</DialogTitle>
          <DialogDescription>{t("Tiiny가 지원하는 Qwen3.5-9B, Z-Image-Turbo 계열의 safetensors 모델을 가져옵니다.")}</DialogDescription>
        </DialogHeader>
        <form className="field-stack" onSubmit={submit}>
          <label className="form-field"><span>{t("모델 URL")}</span><Input type="url" name="url" placeholder={t("https://huggingface.co/조직/모델")} required disabled={pending} /></label>
          <label className="form-field"><span>{t("설명 (선택)")}</span><Textarea name="description" maxLength={3000} disabled={pending} /></label>
          {error && <Notice>{error}</Notice>}
          <DialogFooter>
            <Button variant="outline" onClick={() => close(false)} disabled={pending}>{t("닫기")}</Button>
            <Button type="submit" disabled={pending}>{pending && <LoaderCircle data-icon="inline-start" className="animate-spin" />}{pending ? t("가져오는 중") : t("가져오기")}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
