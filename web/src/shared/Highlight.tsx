import hljs from "highlight.js/lib/core"
import bash from "highlight.js/lib/languages/bash"
import python from "highlight.js/lib/languages/python"
import json from "highlight.js/lib/languages/json"
import yaml from "highlight.js/lib/languages/yaml"
import powershell from "highlight.js/lib/languages/powershell"

for (const [name, grammar] of Object.entries({ bash, python, json, yaml, powershell })) {
  hljs.registerLanguage(name, grammar)
}

export default function Highlight({ source, language }: { source: string; language: string }) {
  if (!hljs.getLanguage(language)) return source
  // Only the highlighter's escaped output goes through this sink.
  return <span dangerouslySetInnerHTML={{ __html: hljs.highlight(source, { language }).value }} />
}
