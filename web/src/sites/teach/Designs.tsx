import { DesignList, DesignPage } from "@/shared/Designs"

const BASE = "/teach/designs"

/** The Range designs that can be given to people. */
export const Designs = () => <DesignList base={BASE} title="Range designs" line="What people may launch, once published. See what each one builds, set who sees it, and retire it." />

export const Design = () => <DesignPage base={BASE} />
