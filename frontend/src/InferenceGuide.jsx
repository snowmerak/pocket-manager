import { useState } from "react"
import { CodeXml, Copy } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { inferenceExample } from "./inferenceExamples"
import { t } from "./i18n"
import { Segmented } from "./shared"

const languages = [["curl", "cURL"], ["powershell", "PowerShell"], ["bash", "Bash"], ["python", "Python"]]
const ocrTypes = [["ocr", "문자 인식"], ["ocr-layout", "문서 레이아웃"]]
const requirements = {
  curl: "Bash나 Git Bash에서 cURL 8.3 이상으로 실행하세요.",
  bash: "Bash와 cURL 8.3 이상이 필요합니다.",
  powershell: "PowerShell 7 이상에서 실행하세요.",
  python: "Python에서 requests 패키지가 필요합니다.",
}

export function InferenceGuide({ address, mode, modeLabel, model }) {
  const [language, setLanguage] = useState("curl")
  const [ocrType, setOCRType] = useState("ocr")
  const [copyStatus, setCopyStatus] = useState("")
  const script = inferenceExample(address, mode === "ocr" ? ocrType : mode, model, language)

  async function copy() {
    try {
      await navigator.clipboard.writeText(script)
      setCopyStatus("복사됨")
    } catch {
      setCopyStatus("복사하지 못했습니다.")
    }
  }

  return (
    <Dialog onOpenChange={() => setCopyStatus("")}>
      <DialogTrigger render={<Button variant="outline" />}>
        <CodeXml data-icon="inline-start" />{t("API 가이드")}
      </DialogTrigger>
      <DialogContent className="management-dialog sm:max-w-3xl">
        <DialogHeader className="pr-7">
          <DialogTitle>{t("{0} API 가이드", t(modeLabel))}</DialogTitle>
          <DialogDescription>{t("터미널에 TIINY_API_KEY 환경 변수를 설정하고 예제를 실행하세요.")}</DialogDescription>
        </DialogHeader>
        <div className="toolbar-actions">
          <Segmented label={t("스크립트 형식")} options={languages} value={language} onChange={(next) => {
            setLanguage(next)
            setCopyStatus("")
          }} />
          {mode === "ocr" && <Segmented label={t("OCR 모드")} options={ocrTypes} value={ocrType} onChange={(next) => {
            setOCRType(next)
            setCopyStatus("")
          }} />}
        </div>
        <p className="quiet">{t(requirements[language])}</p>
        {!model && <p className="quiet">{t("호환 모델을 로드하거나 예제의 MODEL_ID를 이미 로드된 모델 ID로 바꾸세요.")}</p>}
        <textarea className="inference-guide-code" aria-label={t("API 예제")} value={script} readOnly wrap="off" rows={14} spellCheck={false} />
        {mode === "video" && <p className="quiet">{t(
          "응답의 영상 ID로 {0}에서 상태를 확인하세요. 완료되면 {1}에서 MP4를 받습니다.",
          "GET /v1/videos/VIDEO_ID", "GET /v1/videos/VIDEO_ID/content",
        )}</p>}
        <div className="toolbar-actions">
          <Button onClick={copy}><Copy data-icon="inline-start" />{t("복사")}</Button>
          <span className="quiet" role="status">{t(copyStatus)}</span>
        </div>
      </DialogContent>
    </Dialog>
  )
}
