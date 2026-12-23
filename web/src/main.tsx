import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { BrowserRouter } from "react-router"
import { ApiError, FRESH } from "@/api/client"
import { App } from "./App"
import "./index.css"

// A role can be taken away while a page is open. A refusal reads again who this is, which closes a site they may no
// longer enter.
const refused = (e: Error) => { if (e instanceof ApiError && e.status === 403) queryClient.invalidateQueries({ queryKey: ["me"] }) }
const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, staleTime: FRESH, refetchOnWindowFocus: "always" } }, queryCache: new QueryCache({ onError: refused }),
  // Whatever was changed, what the next page asks for is read again.
  mutationCache: new MutationCache({ onError: refused, onSuccess: () => { void queryClient.invalidateQueries({ refetchType: "none" }) } }),
})

// After an upgrade an open tab may ask for a file that is gone: read the new page, once.
window.addEventListener("vite:preloadError", (e) => {
  if (Date.now() - Number(sessionStorage.getItem("reloaded")) < 60_000) return
  sessionStorage.setItem("reloaded", String(Date.now()))
  e.preventDefault()
  window.location.reload()
})

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
