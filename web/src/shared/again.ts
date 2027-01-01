import { useQueryClient } from "@tanstack/react-query"

/** What is read again after a change to an Organization, its people or its qualifications, whichever site makes it. */
export const ORG = ["me", "org", "org-chart", "org-page", "org-people", "org-profile", "accounts", "work-role", "work-role-choices", "learn-roles", "waiting", "skillbook", "readiness", "people", "pickable", "classes", "names"]
export const useAgain = () => { const qc = useQueryClient(); return () => Promise.all(ORG.map((k) => qc.invalidateQueries({ queryKey: [k] }))) }
