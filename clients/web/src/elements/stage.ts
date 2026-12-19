import { h } from "./dom.js";
import { views } from "./steps/index.js";
import type { StepView, ViewHost } from "./steps/view.js";

/** Where a flow's current step shows: the step's view, built when the flow arrives and kept in step with its state. */
export class Stage {
  readonly element = h("div", { part: "step" });
  private view: StepView | null = null;
  private step = "";

  /**
   * Brings the view in line with the flow. Answers whether the flow arrived at another step, and whether
   * it is the first one shown; a view built anew takes the focus when the element had it.
   */
  show(host: ViewHost, autofocus = false): { arrived: boolean; first: boolean } {
    const state = host.flow.getState();
    if (state.step === this.step && this.view && !this.view.stale?.(state)) {
      this.view.update(state);
      return { arrived: false, first: false };
    }
    const first = this.step === "";
    const arrived = state.step !== this.step;
    const root = this.element.getRootNode() as ShadowRoot | Document;
    const focused = root.activeElement !== null || (first && autofocus);
    this.draw(host);
    if (focused) this.view?.focus();
    return { arrived, first };
  }

  /** Builds the current step's view again, as for other strings. */
  draw(host: ViewHost): void {
    const state = host.flow.getState();
    const factory = views[state.step];
    if (!factory) return;
    this.clear();
    this.view = factory(host, state);
    this.step = state.step;
    this.element.replaceChildren(this.view.element);
    this.element.setAttribute("lang", host.locale);
    this.view.update(state);
  }

  focus(): void {
    this.view?.focus();
  }

  /** Forgets the step shown, for another flow. */
  reset(): void {
    this.clear();
    this.step = "";
  }

  clear(): void {
    this.view?.destroy?.();
    this.view = null;
  }
}
