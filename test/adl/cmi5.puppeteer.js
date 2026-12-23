// The suite's own configuration opens devtools, which needs a display: Chromium exits and jest waits forever. Chromium 92
// also kills its GPU process under its own sandbox on a current kernel.
module.exports = {launch: {headless: true, args: ["--disable-gpu", "--no-sandbox", "--disable-dev-shm-usage"]}};
