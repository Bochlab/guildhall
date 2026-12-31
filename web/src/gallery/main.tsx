import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { BrowserRouter } from "react-router"
import { Gallery } from "./Gallery"
import "../index.css"

// Every part of the UI on one page, for whoever builds one: npm --prefix web run gallery. The build leaves it out.
createRoot(document.getElementById("root")!).render(
  <StrictMode><QueryClientProvider client={new QueryClient()}><BrowserRouter><Gallery /></BrowserRouter></QueryClientProvider></StrictMode>,
)
