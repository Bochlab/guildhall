// Prints the failing cases of a run's log, one a line, by the titles above them; the counts go to stderr.
const fs = require("fs"),
    [dir] = process.argv.slice(2),
    [name] = fs.readdirSync(dir).filter(f => f.endsWith(".log")),
    run = JSON.parse(fs.readFileSync(dir + "/" + name)),
    failed = [];
let cases = 0, passed = 0;

const walk = (node, above) => {
    const at = node.title ? [...above, node.title.replace(/\s+/g, " ").trim()] : above;
    if (node.tests && node.tests.length) {
        node.tests.forEach(t => walk(t, at));
        return;
    }
    cases++;
    if (node.status === "passed") {
        passed++;
    } else {
        failed.push(at.join(" > "));
        if (process.env.WHY) console.error("- " + at.join(" > ") + "\n    " + String(node.error).slice(0, 300));
    }
};
walk(run.log, []);
console.error(`cases ${cases}, passed ${passed}, failed ${failed.length}; the suite says ${JSON.stringify(run.summary)}, ${run.state}`);
if (run.state !== "finished") process.exit(1);
console.log(failed.sort().join("\n"));
