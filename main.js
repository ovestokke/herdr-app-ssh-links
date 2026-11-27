import { View, div } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { checking, theme, window } from "herdr";
import { helper } from "./mod-lib.js";

export default class SSHTunnels extends View {
    init(_props, cx) {
        this.rows = [];
        this.error = "";
        this.snapshot = "";
        this.pending = null;
        if (checking()) return;
        this.refresh(cx);
        cx.timer.every(2000, (cx) => {
            if (window()?.visible) this.refresh(cx);
        });
    }

    refresh(cx, id) {
        if (this.pending && !id) return;
        const job = {};
        this.pending = job;
        cx.spawn(async (cx) => {
            try {
                const output = await helper(id ? "stop" : "list", id ? [id] : [], id ? 22000 : 5000);
                if (this.pending !== job) return;
                if (output !== this.snapshot || this.error) {
                    this.rows = JSON.parse(output).tunnels;
                    this.snapshot = output;
                    this.error = "";
                    cx.notify();
                }
            } catch (error) {
                if (this.pending !== job) return;
                const message = String(error?.message ?? error);
                if (message !== this.error) {
                    this.error = message;
                    cx.notify();
                }
            } finally {
                if (this.pending === job) this.pending = null;
            }
        });
    }

    render() {
        const t = theme();
        const panel = v_flex().size_full().bg(t.surface).text_color(t.foreground).p(16).gap(10);
        panel.child(div().text_size(17).font_semibold().child("SSH Tunnels"));
        if (this.error) panel.child(div().text_size(13).text_color(t.muted).child(this.error));
        if (!this.rows.length && !this.error) {
            panel.child(div().text_size(13).text_color(t.muted).child("No active tunnels. Open a loopback link from a remote terminal to start one."));
        }
        return panel.child(v_flex().id("tunnels").flex_1().gap(4).overflow_y_scrollbar().children(
            this.rows.map((row) => {
                const host = row.host.includes(":") ? `[${row.host}]` : row.host;
                return h_flex().items_center().justify_between().gap(12).p(8).bg(t.raised)
                    .child(v_flex().min_w(0).gap(2)
                        .child(div().truncate().text_size(14).child(row.machine))
                        .child(div().text_size(12).text_color(t.muted).child(`${host}:${row.port}`)))
                    .child(div().id(`stop-${row.id}`).px(10).py(4).rounded(4).text_size(13)
                        .hover((s) => s.bg(t.surface)).child("Stop")
                        .on_click((_event, cx) => this.refresh(cx, row.id)));
            })
        ));
    }
}
