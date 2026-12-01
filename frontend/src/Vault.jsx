import { useCallback, useState } from "react"
import { ChevronLeft, ChevronRight, Download, LoaderCircle, RefreshCw, Search, Upload } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { VaultSummary } from "./VaultSummary"
import { Notice, Segmented, errorMessage, formatStorageSize, tiiny, useTiinyQuery } from "./shared"
import { localFormatter, t } from "./i18n"

const sections = [["files", "파일"], ["search", "의미 검색"], ["summary", "자동 요약"]]
const indexLabels = {
  indexed: "인덱싱 완료", queued: "대기 중", processing: "처리 중", failed: "실패", unvectorized: "미인덱싱",
}

export function Vault({ active }) {
  const [section, setSection] = useState("files")

  return (
    <>
      <div className="page-heading"><h1>Vault</h1></div>
      <div className="vault-tabs"><Segmented label={t("Vault 메뉴")} options={sections} value={section} onChange={setSection} /></div>
      <div hidden={section !== "files"}><VaultFiles active={active && section === "files"} /></div>
      <div hidden={section !== "search"}><VaultSearch /></div>
      <div hidden={section !== "summary"}><VaultSummary active={active && section === "summary"} /></div>
    </>
  )
}

function VaultFiles({ active }) {
  const [offset, setOffset] = useState(0)
  const [pending, setPending] = useState(false)
  const [notice, setNotice] = useState("")
  const [error, setError] = useState("")
  const [confirm, setConfirm] = useState(null)
  const [name, setName] = useState("")
  const request = useCallback(() => tiiny.VaultFiles(offset), [offset])
  const listing = useTiinyQuery(request, active, 6000)
  const data = listing.data?.offset === offset ? listing.data : null
  const files = data?.files ?? []
  const rename = confirm?.action === "rename"

  function choose(action, file) {
    setError("")
    setName(file.name)
    setConfirm({ action, file })
  }

  function closeDialog() {
    if (pending) return
    setError("")
    setConfirm(null)
  }

  async function run(action, message, nextOffset = offset) {
    if (pending) return false
    setPending(true)
    setError("")
    setNotice("")
    try {
      if (await action() === false) return false
      setNotice(message)
      if (nextOffset !== offset) setOffset(nextOffset)
      else void listing.refresh()
      return true
    } catch (error) {
      setError(errorMessage(error))
      return false
    } finally {
      setPending(false)
    }
  }

  async function submit(event) {
    event.preventDefault()
    if (!confirm) return
    const { id } = confirm.file
    if (rename) {
      if (await run(() => tiiny.RenameVaultFile(id, name), "파일 이름을 변경했습니다.")) setConfirm(null)
    } else {
      const nextOffset = files.length === 1 && data ? Math.max(0, offset - data.limit) : offset
      if (await run(() => tiiny.DeleteVaultFile(id), "파일을 삭제했습니다.", nextOffset)) setConfirm(null)
    }
  }

  return (
    <>
      <div className="vault-file-toolbar">
        <p className="quiet">{t("파일을 의미 검색하려면 임베딩 모델을 로드하고 인덱싱하세요.")}</p>
        <div className="toolbar-actions">
          <Button variant="outline" onClick={listing.refresh} disabled={listing.loading}>
            <RefreshCw data-icon="inline-start" />{t("새로고침")}</Button>
          <Button disabled={pending} onClick={() => run(() => tiiny.UploadVaultFile(t("Vault에 올릴 파일 선택")), "파일을 올렸습니다.", 0)}>
            <Upload data-icon="inline-start" />{t("파일 올리기")}</Button>
        </div>
      </div>
      {pending && !confirm && <p className="vault-progress quiet" role="status"><LoaderCircle size={15} className="animate-spin" />{t("Vault 작업 진행 중")}</p>}
      {notice && <p className="operation-status" role="status">{t(notice)}</p>}
      {error && !confirm && <Notice>{error}</Notice>}
      {listing.error && <Notice action={listing.refresh}>{listing.error}</Notice>}
      <section className="surface" aria-labelledby="vault-files-title">
        <div className="surface-heading"><h2 id="vault-files-title">{t("Vault 파일")}</h2>{data && <Badge variant="secondary">{t("{0}개", data.total)}</Badge>}</div>
        <div className="table-scroll">
          <table className="data-table vault-files-table">
            <thead><tr><th scope="col">{t("파일")}</th><th scope="col">{t("크기")}</th><th scope="col">{t("인덱싱 상태")}</th><th scope="col">{t("작업")}</th></tr></thead>
            <tbody>
              {files.map((file) => (
                <tr key={file.id}>
                  <td className="vault-file-name"><strong>{file.name}</strong></td>
                  <td>{formatStorageSize(file.bytes)}</td>
                  <td><Badge variant={file.index === "indexed" ? "secondary" : "outline"}>{t(indexLabels[file.index] ?? "확인 불가")}</Badge></td>
                  <td><div className="row-actions">
                    <Button size="sm" variant="outline" aria-label={t("{0} 다운로드", file.name)} disabled={pending}
                      onClick={() => run(() => tiiny.DownloadVaultFile(file.id, file.name, t("Vault 파일 저장")), "파일을 저장했습니다.")}><Download data-icon="inline-start" />{t("다운로드")}</Button>
                    <Button size="sm" variant="ghost" aria-label={t("{0} 인덱싱", file.name)}
                      disabled={pending || ["indexed", "queued", "processing"].includes(file.index)}
                      onClick={() => run(() => tiiny.IndexVaultFile(file.id), "인덱싱을 요청했습니다.")}>{t("인덱싱")}</Button>
                    <Button size="sm" variant="ghost" aria-label={t("{0} 이름 변경", file.name)} disabled={pending} onClick={() => choose("rename", file)}>{t("이름 변경")}</Button>
                    <Button size="sm" variant="ghost" aria-label={t("{0} 삭제", file.name)} disabled={pending} onClick={() => choose("delete", file)}>{t("삭제")}</Button>
                  </div></td>
                </tr>
              ))}
              {!files.length && <tr><td className="table-empty" colSpan={4}>{listing.error ? t("Vault 파일 목록을 불러올 수 없습니다.") : data ? t("이 페이지에 파일이 없습니다.") : t("Vault 파일을 불러오는 중입니다.")}</td></tr>}
            </tbody>
          </table>
        </div>
        {data && (offset > 0 || data.total > data.limit) && <div className="surface-inset vault-pagination">
          <span className="quiet">{files.length ? `${offset + 1}–${offset + files.length} / ${data.total}` : t("{0}개", data.total)}</span>
          <Button size="icon-sm" variant="outline" aria-label={t("이전 파일 페이지")} disabled={pending || !offset} onClick={() => setOffset(Math.max(0, offset - data.limit))}><ChevronLeft /></Button>
          <Button size="icon-sm" variant="outline" aria-label={t("다음 파일 페이지")} disabled={pending || offset + data.limit >= data.total} onClick={() => setOffset(offset + data.limit)}><ChevronRight /></Button>
        </div>}
      </section>
      <Dialog open={Boolean(confirm)} onOpenChange={(open) => { if (!open) closeDialog() }}>
        {confirm && <DialogContent showCloseButton={false}>
          <form className="vault-form" onSubmit={submit}>
            <DialogHeader>
              <DialogTitle>{rename ? t("파일 이름 변경") : t("Vault 파일 삭제")}</DialogTitle>
              <DialogDescription>{rename ? confirm.file.name : t("‘{0}’ 파일과 검색 인덱스를 장치에서 삭제합니다.", confirm.file.name)}</DialogDescription>
            </DialogHeader>
            {rename && <label className="form-field">{t("새 파일 이름")}<Input value={name} onChange={(event) => setName(event.target.value)} required disabled={pending} /></label>}
            {error && <Notice>{error}</Notice>}
            <DialogFooter>
              <Button variant="outline" type="button" disabled={pending} onClick={closeDialog}>{t("취소")}</Button>
              <Button variant={rename ? "default" : "destructive"} type="submit" disabled={pending || (rename && (!name.trim() || name.trim() === confirm.file.name))}>
                {pending ? t("처리 중") : rename ? t("이름 변경") : t("삭제")}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>}
      </Dialog>
    </>
  )
}

function VaultSearch() {
  const dateFormat = localFormatter(Intl.DateTimeFormat, { dateStyle: "medium", timeStyle: "short" })
  const [question, setQuestion] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  const [results, setResults] = useState(null)

  async function search(event) {
    event.preventDefault()
    if (pending || !question.trim()) return
    setPending(true)
    setError("")
    setResults(null)
    try {
      setResults(await tiiny.QueryVault(question))
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setPending(false)
    }
  }

  return (
    <>
      <form className="surface surface-inset vault-form" onSubmit={search}>
        <label className="form-field">{t("Vault 검색어")}<Input value={question} onChange={(event) => setQuestion(event.target.value)} placeholder={t("예: 지난주 회의에서 정한 일정은?")} maxLength={2000} required disabled={pending} />
        </label>
        <Button type="submit" disabled={pending || !question.trim()}>{pending ? <LoaderCircle className="animate-spin" /> : <Search />}{pending ? t("검색 중") : t("검색")}</Button>
      </form>
      {error && <Notice>{error}</Notice>}
      {results !== null && <section className="surface vault-results" aria-labelledby="vault-search-title">
        <div className="surface-heading"><h2 id="vault-search-title">{t("검색 결과")}</h2><Badge variant="secondary">{t("{0}건", results.length)}</Badge></div>
        {results.length ? <ul>{results.map((match, index) => {
          const timestamp = Date.parse(match.timestamp)
          return <li className="surface-inset" key={index}>
            <div className="vault-result-source"><strong>{match.name || t("Vault 메모리")}</strong>{Number.isFinite(timestamp) && <span className="quiet">{dateFormat.format(timestamp)}</span>}</div>
            <p>{match.text}</p>
          </li>
        })}</ul> : <p className="surface-inset quiet" role="status">{t("관련 검색 결과가 없습니다.")}</p>}
      </section>}
    </>
  )
}
