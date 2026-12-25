import { DesignList, DesignPage } from "@/shared/Designs"

const BASE = "/teach/designs"

/** The Range designs that can be given to people. */
export const Designs = () => <DesignList base={BASE} title="Range designs" />

export const Design = () => <DesignPage base={BASE} />
