import { hc, notify } from "herdr";
import { helper } from "./mod-lib.js";

const candidate = /^https?:\/\/(?:localhost|127(?:\.[0-9]{1,3}){3}|\[::1\])(?::[0-9]+)?(?:[/?#]|$)/i;

export async function handleLink({ link, source }) {
    if (link.kind !== "url" || !source.machine || !candidate.test(link.url)) return "pass";

    try {
        const result = await hc(["machine", "ls", "--json"]);
        if (result.code !== 0) throw new Error(result.stderr.trim() || "Could not look up Herdr machines.");
        const machine = JSON.parse(result.stdout).machines.find((row) => row.name === source.machine);
        if (!machine || machine.temporary || machine.via || !machine.target) return "pass";
        if (machine.state !== "connected") throw new Error(`${source.machine} is not connected in Herdr.`);
        if (await helper("open", [source.machine, machine.target, link.url]) === null) return "pass";
    } catch (error) {
        notify({ title: "SSH link could not be opened", body: String(error?.message ?? error), level: "error" });
    }
    return "handled";
}
