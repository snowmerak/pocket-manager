const samples = {
  chat: {
    path: "/v1/chat/completions",
    body: {
      messages: [{ role: "user", content: "Reply with a short greeting." }],
      max_tokens: 64,
      stream: false,
    },
  },
  ocr: {
    path: "/v1/ocr",
    modelInQuery: true,
    body: { response_format: "json" },
    encodedFile: { name: "image.png", field: "input", prefix: "data:image/png;base64," },
  },
  "ocr-layout": {
    path: "/v1/ocr/layout",
    modelInQuery: true,
    body: { response_format: "json" },
    encodedFile: { name: "image.png", field: "input", prefix: "" },
  },
  image: {
    path: "/v1/image/generate",
    body: { prompt: "A red balloon on a white background" },
    output: "tiiny-image.png",
    timeout: 300,
  },
  video: {
    path: "/v1/videos",
    body: { prompt: "A red balloon floats gently against a white background" },
    timeout: 20,
  },
  decision: {
    path: "/v1/systemone",
    body: {
      state: "The package arrived at the destination.",
      questions: {
        status: {
          type: "choice",
          instructions: "Classify the delivery status.",
          criteria: { delivered: "The package arrived", in_transit: "The package is on its way" },
        },
      },
    },
    timeout: 250,
  },
  embedding: {
    path: "/v1/embeddings",
    body: { input: ["A short passage to index."], encoding_format: "float" },
  },
  tts: {
    path: "/v1/audio/speech",
    body: { input: "Hello from Tiiny.", response_format: "wav" },
    output: "tiiny-speech.wav",
    timeout: 240,
  },
  voice: {
    path: "/v1/audio/speech",
    body: {
      input: "Hello from Tiiny.",
      ref_text: "Replace this with the transcript of reference.wav.",
      response_format: "wav",
    },
    encodedFile: { name: "reference.wav", field: "ref_audio", prefix: "" },
    output: "tiiny-voice.wav",
    timeout: 240,
  },
  asr: {
    path: "/v1/audio/transcriptions",
    body: { response_format: "json" },
    multipartFile: "speech.wav",
    timeout: 240,
  },
}

const shellQuote = (value) => "'" + value.replaceAll("'", "'\"'\"'") + "'"
const powerShellQuote = (value) => "'" + value.replaceAll("'", "''") + "'"

function curlExample({ url, body, encodedFile, multipartFile, output, timeout }) {
  const lines = [
    "curl " + (output ? "--fail" : "--fail-with-body") + " --silent --show-error --noproxy '*'",
    "  --connect-timeout 5 --max-time " + timeout,
    "  --variable '%TIINY_API_KEY'",
    "  --expand-header 'Authorization: Bearer {{TIINY_API_KEY}}'",
  ]
  let stdin = ""
  if (multipartFile) {
    lines[0] = "printf '%s' " + shellQuote(body.model) + " | " + lines[0]
    lines.push("  --form 'model=<-'")
    lines.push("  --form-string " + shellQuote("response_format=" + body.response_format))
    lines.push("  --form " + shellQuote("file=@" + multipartFile))
  } else {
    lines.push("  --header 'Content-Type: application/json'")
    stdin = JSON.stringify(body, null, 2)
    if (encodedFile) {
      const { name, field, prefix } = encodedFile
      // Read the rest of the JSON verbatim and expand only the file field.
      stdin = stdin.slice(0, -2)
      lines.push("  --variable 'payload@-'")
      lines.push("  --variable " + shellQuote("upload@" + name))
      lines.push("  --expand-data-binary " + shellQuote(
        '{{payload}}, "' + field + '": "' + prefix + '{{upload:b64}}"}',
      ))
    } else {
      lines.push("  --data-binary @-")
    }
  }
  if (output) lines.push("  --output " + shellQuote(output))
  lines.push("  " + shellQuote(url))
  const command = lines.join(" \\\n")
  return stdin ? command + " <<'JSON'\n" + stdin + "\nJSON" : command
}

function powerShellExample({ url, body, encodedFile, multipartFile, output, timeout }) {
  const lines = [
    "if (-not $env:TIINY_API_KEY) { throw 'Set TIINY_API_KEY.' }",
    "$headers = @{ Authorization = 'Bearer ' + $env:TIINY_API_KEY }",
    "$request = @{",
    "  Uri = " + powerShellQuote(url),
    "  Method = 'Post'",
    "  Headers = $headers",
    "  TimeoutSec = " + timeout,
    "  NoProxy = $true",
    "  MaximumRedirection = 0",
    "}",
    "",
  ]
  if (multipartFile) {
    lines.push("$request.Form = @{")
    lines.push(...Object.entries(body).map(([key, value]) => "  " + key + " = " + powerShellQuote(value)))
    lines.push("  file = Get-Item -LiteralPath " + powerShellQuote(multipartFile) + " -ErrorAction Stop", "}")
  } else {
    lines.push("$body = @'", JSON.stringify(body, null, 2), "'@ | ConvertFrom-Json -AsHashtable")
    if (encodedFile) {
      const { name, field, prefix } = encodedFile
      lines.push("$file = Get-Item -LiteralPath " + powerShellQuote(name) + " -ErrorAction Stop")
      const encoded = "[Convert]::ToBase64String([IO.File]::ReadAllBytes($file.FullName))"
      lines.push("$body." + field + " = " + (prefix ? powerShellQuote(prefix) + " + " : "") + encoded)
    }
    lines.push("$request.ContentType = 'application/json; charset=utf-8'")
    lines.push("$request.Body = $body | ConvertTo-Json -Depth 10 -Compress")
  }
  lines.push("", output
    ? "Invoke-WebRequest @request -OutFile " + powerShellQuote(output)
    : "Invoke-RestMethod @request | ConvertTo-Json -Depth 20")
  return lines.join("\n")
}

function pythonExample({ url, body, encodedFile, multipartFile, output, timeout }) {
  const lines = [
    "# Install once: python -m pip install requests",
    "import json",
    "import os",
  ]
  if (encodedFile) lines.push("from base64 import b64encode")
  if (encodedFile || output) lines.push("from pathlib import Path")
  lines.push("", "import requests", "",
    "api_key = os.environ.get('TIINY_API_KEY')",
    "if not api_key:",
    "    raise SystemExit('Set TIINY_API_KEY.')",
    "",
    "url = " + JSON.stringify(url),
    "payload = json.loads(r'''" + JSON.stringify(body, null, 2).replaceAll("'", "\\u0027") + "''')",
  )
  if (encodedFile) {
    const { name, field, prefix } = encodedFile
    lines.push("encoded = b64encode(Path(" + JSON.stringify(name) + ").read_bytes()).decode('ascii')")
    lines.push("payload[" + JSON.stringify(field) + "] = " + (prefix ? JSON.stringify(prefix) + " + " : "") + "encoded")
  }
  lines.push("", "with requests.Session() as session:", "    session.trust_env = False",
    "    session.headers['Authorization'] = f'Bearer {api_key}'")
  const options = "timeout=(5, " + timeout + "), allow_redirects=False"
  if (multipartFile) {
    lines.push("    with open(" + JSON.stringify(multipartFile) + ", 'rb') as audio:")
    lines.push("        response = session.post(url, data=payload, files={'file': audio}, " + options + ")")
  } else {
    lines.push("    response = session.post(url, json=payload, " + options + ")")
  }
  lines.push("", "response.raise_for_status()", output
    ? "Path(" + JSON.stringify(output) + ").write_bytes(response.content)"
    : "print(json.dumps(response.json(), ensure_ascii=False, indent=2))")
  return lines.join("\n")
}

export function inferenceExample(address, mode, model, language) {
  const host = address.includes(":") ? "[" + address.replace("%", "%25") + "]" : address
  const { path, modelInQuery, body, timeout = 120, ...options } = samples[mode]
  const modelId = model || "MODEL_ID"
  const request = {
    ...options,
    url: "http://" + host + path + (modelInQuery ? "?model=" + encodeURIComponent(modelId) : ""),
    body: modelInQuery ? body : { model: modelId, ...body },
    timeout,
  }
  switch (language) {
    case "powershell": return powerShellExample(request)
    case "python": return pythonExample(request)
    case "bash":
      return [
        "#!/usr/bin/env bash",
        "set -euo pipefail",
        'if [[ -z "$' + '{TIINY_API_KEY:-}" ]]; then',
        '  echo "Set TIINY_API_KEY." >&2',
        "  exit 1",
        "fi",
        "",
        curlExample(request),
      ].join("\n")
    default: return curlExample(request)
  }
}
