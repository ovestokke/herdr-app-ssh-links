import { appHome, exec } from "herdr";

export async function helper(command, args = [], timeout = 25000) {
    const home = appHome();
    const executable = `${home}/mods/herdr-app-ssh-links/ssh-links-helper`;
    const result = await exec(executable, [`${home}/ssh-links`, command, ...args], { timeout });
    if (result.code === 10 && command === "open") return null;
    if (result.code !== 0) throw new Error(result.stderr.trim() || "SSH Links helper failed.");
    return result.stdout;
}
