// The ADL LMS test suite's adapter for Guildhall. GUILDHALL_ADL_URL is TestADLServer's own listener (internal/server/adl_test.go),
// which does each step through Guildhall's API as an Admin or a Trainee does; AUs play from the publisher site.
const Wreck = require("@hapi/wreck"),
    {InvalidPackageError} = require("./errors"),
    base = process.env.GUILDHALL_ADL_URL;

const post = async (path, payload, headers = {}) => {
    const res = await Wreck.request("POST", base + path, {payload, headers}),
        body = (await Wreck.read(res)).toString();

    if (res.statusCode === 422) {
        throw new InvalidPackageError(body);
    }
    if (res.statusCode !== 200) {
        throw new Error(`${path}: ${res.statusCode} ${body}`);
    }

    return JSON.parse(body);
};

module.exports = {
    setup: async () => {},
    teardown: async () => {},
    cleanup: async () => {},
    importCourse: async (stream, contentType, filename) =>
        (await post(`/courses?file=${encodeURIComponent(filename)}`, stream, {"Content-Type": contentType})).id,
    getLaunchUrl: async (courseId, auIndex, actor, {registration, launchMode}) =>
        (await post(`/courses/${courseId}/aus/${auIndex}/launch`, {registration, launchMode})).url,
    getLrsEndpoint: () => `${base}/xapi`,
    getLrsAuthHeader: () => "Basic c3VpdGU6c3VpdGU=",
    hasWaive: () => true,
    waiveAU: (registration, auIndex, reason) => post(`/registrations/${registration}/waive/${auIndex}`, {reason}),
    hasAbandon: () => true,
    abandonSession: (sessionId) => post(`/sessions/${sessionId}/abandon`, {})
};
