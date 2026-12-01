import { useState } from "react"
import { RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { fetchDownloaded } from "./Models"
import { Notice, errorMessage, isChatModel, tiiny, useTiinyQuery } from "./shared"
import { t } from "./i18n"

const deviceDefaultModel = "__device-default__"

export function VaultSummary({ active }) {
  const summary = useTiinyQuery(tiiny.VaultSummary, active)
  const downloaded = useTiinyQuery(fetchDownloaded, active)
  const [draftTime, setDraftTime] = useState(null)
  const [draftModel, setDraftModel] = useState(null)
  const [saving, setSaving] = useState("")
  const [status, setStatus] = useState("")
  const [error, setError] = useState("")
  const config = summary.data
  const choices = (downloaded.data ?? []).filter(isChatModel)
  const currentModel = config?.model || (config?.enabled ? deviceDefaultModel : "")
  const time = draftTime ?? config?.time ?? ""
  const model = draftModel ?? currentModel

  async function save(event, field) {
    event.preventDefault()
    if (saving) return
    setSaving(field)
    setStatus("")
    setError("")
    try {
      if (field === "time") await tiiny.SetVaultSummaryTime(time)
      else await tiiny.SetVaultSummaryModel(model)
      await summary.refresh()
      if (field === "time") setDraftTime(null)
      else setDraftModel(null)
      setStatus("자동 요약 설정을 저장했습니다.")
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setSaving("")
    }
  }

  function refresh() {
    void summary.refresh()
    void downloaded.refresh()
  }

  return (
    <section className="surface" aria-labelledby="vault-summary-title">
      <div className="surface-heading">
        <div className="toolbar-actions">
          <h2 id="vault-summary-title">{t("대화 자동 요약")}</h2>
          {config && <Badge variant={config.enabled ? "secondary" : "outline"}>{config.enabled ? t("켜짐") : t("꺼짐")}</Badge>}
        </div>
        <Button variant="outline" size="sm" disabled={summary.loading || Boolean(saving)} onClick={refresh}>
          <RefreshCw data-icon="inline-start" />{t("새로고침")}</Button>
      </div>
      <div className="surface-inset">
        {summary.error && <Notice action={refresh}>{summary.error}</Notice>}
        {error && <Notice>{error}</Notice>}
        {status && <p className="operation-status" role="status">{t(status)}</p>}
        {config ? (
          <div className="vault-summary-fields">
            <form className="vault-form" onSubmit={(event) => save(event, "time")}>
              <label className="form-field">{t("요약 시작 시각")}<Input type="time" required value={time} onInput={(event) => setDraftTime(event.currentTarget.value)} disabled={Boolean(saving)} />
              </label>
              <Button type="submit" disabled={Boolean(saving) || !time || time === config.time}>{saving === "time" ? t("저장 중") : t("시각 저장")}</Button>
            </form>
            <form className="vault-form" onSubmit={(event) => save(event, "model")}>
              {downloaded.error && <Notice action={downloaded.refresh}>{downloaded.error}</Notice>}
              <label className="form-field">{t("요약 모델")}<select className="native-select" value={model} onChange={(event) => setDraftModel(event.target.value)} disabled={Boolean(saving)}>
                  <option value="">{t("사용 안 함")}</option>
                  {currentModel === deviceDefaultModel && <option value={deviceDefaultModel}>{t("장치 기본 설정")}</option>}
                  {config.model && !choices.some(({ id }) => id === config.model) && <option value={config.model}>{config.model}</option>}
                  {choices.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
                </select>
              </label>
              <Button type="submit" disabled={Boolean(saving) || model === currentModel}>{saving === "model" ? t("저장 중") : t("모델 저장")}</Button>
            </form>
          </div>
        ) : !summary.error && <p className="quiet" role="status">{t("자동 요약 설정을 불러오는 중입니다.")}</p>}
      </div>
    </section>
  )
}
