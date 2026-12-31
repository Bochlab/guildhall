import { useQueryClient } from "@tanstack/react-query"

/** What is read again after a change to an Organization, its people or its Work Roles, whichever site makes it. */
export const ORG = ["me", "org", "org-page", "org-people", "work-role", "work-role-choices", "learn-roles", "waiting", "people", "pickable", "classes", "names"]
export const useAgain = () => { const qc = useQueryClient(); return () => { for (const k of ORG) void qc.invalidateQueries({ queryKey: [k] }) } }
