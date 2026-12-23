# Launch URLs carry a one-use handoff or fetch: a failed navigation puts them in the log and the report. Placeholders use
# square brackets, so a report stays well-formed XML.
s~(https?://[^[:space:]"'<>?#]*)[?#][^[:space:]"'<>]*~\1?[redacted]~g
s~/handoff/[^/[:space:]"'<>?#]+~/handoff/[redacted]~g
s~(auth-token|token|fetch|endpoint)("?[=:]"?|%3D)[^&[:space:]"'<>]+~\1\2[redacted]~gI
