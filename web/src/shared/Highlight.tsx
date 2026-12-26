import hljs from "highlight.js/lib/core"
import bash from "highlight.js/lib/languages/bash"
import python from "highlight.js/lib/languages/python"
import json from "highlight.js/lib/languages/json"
import yaml from "highlight.js/lib/languages/yaml"
import powershell from "highlight.js/lib/languages/powershell"

for (const [name, grammar] of Object.entries({ bash, python, json, yaml, powershell })) {
  hljs.registerLanguage(name, grammar)
}

/** Where the colors of a text go: from, to and the class of each. */
export function colors(source: string, language: string) {
  const all: { from: number; to: number; class: string }[] = []
  if (!hljs.getLanguage(language)) return all
  // The highlighter answers with HTML. A document made to be read runs nothing, and only its text and classes are used.
  // It drops a line break right after <pre>, so there is one to drop.
  const read = new DOMParser().parseFromString("<pre>\n" + hljs.highlight(source, { language }).value, "text/html")
  let at = 0
  const walk = (n: Node) => {
    if (n.nodeType === 3) { at += n.nodeValue!.length; return }
    const from = at
    n.childNodes.forEach(walk)
    if ((n as Element).className) all.push({ from, to: at, class: (n as Element).className })
  }
  walk(read.body)
  return all
}

export default function Highlight({ source, language }: { source: string; language: string }) {
  if (!hljs.getLanguage(language)) return source
  // Only the highlighter's escaped output goes through this sink.
  return <span dangerouslySetInnerHTML={{ __html: hljs.highlight(source, { language }).value }} />
}
