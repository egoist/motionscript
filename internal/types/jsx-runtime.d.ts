import type { Child, ContainerProps, VNode } from "./motionscript"

export function jsx(type: unknown, props: Record<string, unknown> | null): VNode
export function jsxs(type: unknown, props: Record<string, unknown> | null): VNode
export function jsxDEV(type: unknown, props: Record<string, unknown> | null): VNode
export function Fragment(props?: { children?: Child }): VNode

export namespace JSX {
  export type Element = VNode
  export interface ElementChildrenAttribute {
    children: {}
  }
  export interface IntrinsicElements {
    box: ContainerProps
    div: ContainerProps
    column: ContainerProps
    row: ContainerProps
    stack: ContainerProps
    layer: ContainerProps
    grid: ContainerProps
    spacer: ContainerProps
    divider: ContainerProps
    text: ContainerProps
    span: ContainerProps
    p: ContainerProps
  }
}
