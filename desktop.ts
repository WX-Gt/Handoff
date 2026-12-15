// Only boot state crosses the WebView bridge. Git selection stays in the local client.
const bridge=(window as Window & {chrome?:{webview?:{postMessage:(message:string)=>void}}}).chrome?.webview;
export const desktop=!!bridge;
export function signalDesktop(state:"ready"|"error"){

 bridge?.postMessage("workbench-"+state);
}
