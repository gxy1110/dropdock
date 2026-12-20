mod nodes;
mod tray;
mod uploader;

use nodes::{NodeStore, PingInfo, ProbeResult, ServerNode};
use std::sync::Arc;
use tauri::{AppHandle, DragDropEvent, Emitter, Manager, State, WindowEvent};
use tauri_plugin_dialog::DialogExt;
use uploader::{DesktopTask, DesktopTransferConfig, TransferEngine};

struct AppState {
    nodes: Arc<NodeStore>,
    engine: Arc<TransferEngine>,
}

#[tauri::command]
async fn nodes_list(state: State<'_, AppState>) -> Result<Vec<ServerNode>, String> {
    Ok(state.nodes.list().await)
}

#[tauri::command]
async fn nodes_save(state: State<'_, AppState>, node: ServerNode) -> Result<ServerNode, String> {
    Ok(state.nodes.upsert(node).await)
}

#[tauri::command]
async fn nodes_update_token(
    state: State<'_, AppState>,
    node_id: String,
    token: String,
) -> Result<Option<ServerNode>, String> {
    Ok(state.nodes.update_token(&node_id, token).await)
}

#[tauri::command]
async fn nodes_delete(state: State<'_, AppState>, id: String) -> Result<bool, String> {
    Ok(state.nodes.delete(&id).await)
}

#[tauri::command]
async fn nodes_probe(state: State<'_, AppState>, node_id: String) -> Result<ProbeResult, String> {
    state.nodes.probe_node(&node_id).await
}

#[tauri::command]
async fn nodes_ping_url(state: State<'_, AppState>, url: String) -> Result<PingInfo, String> {
    state.nodes.ping_url(&url).await
}

#[tauri::command]
async fn desktop_pick_files(app: AppHandle) -> Result<Vec<String>, String> {
    let (tx, rx) = tokio::sync::oneshot::channel();
    app.dialog().file().pick_files(move |files| {
        let out = files
            .unwrap_or_default()
            .into_iter()
            .filter_map(|fp| fp.into_path().ok())
            .map(|p| p.to_string_lossy().to_string())
            .collect::<Vec<_>>();
        let _ = tx.send(out);
    });
    rx.await.map_err(|e| e.to_string())
}

#[tauri::command]
async fn desktop_pick_folder(app: AppHandle) -> Result<Option<String>, String> {
    let (tx, rx) = tokio::sync::oneshot::channel();
    app.dialog().file().pick_folder(move |folder| {
        let out = folder
            .and_then(|fp| fp.into_path().ok())
            .map(|p| p.to_string_lossy().to_string());
        let _ = tx.send(out);
    });
    rx.await.map_err(|e| e.to_string())
}

#[tauri::command]
async fn desktop_tasks_list(state: State<'_, AppState>) -> Result<Vec<DesktopTask>, String> {
    Ok(state.engine.list_tasks().await)
}

#[tauri::command]
async fn desktop_enqueue_paths(
    state: State<'_, AppState>,
    paths: Vec<String>,
    node_id: String,
    root_id: String,
    target_dir: String,
) -> Result<Vec<DesktopTask>, String> {
    state
        .engine
        .enqueue_paths(paths, node_id, root_id, target_dir)
        .await
}

#[tauri::command]
async fn desktop_pause_task(state: State<'_, AppState>, local_id: String) -> Result<(), String> {
    state.engine.pause_task(&local_id).await;
    Ok(())
}

#[tauri::command]
async fn desktop_resume_task(state: State<'_, AppState>, local_id: String) -> Result<(), String> {
    state.engine.resume_task(&local_id).await;
    Ok(())
}

#[tauri::command]
async fn desktop_cancel_task(
    state: State<'_, AppState>,
    local_id: String,
    delete_server_session: bool,
) -> Result<(), String> {
    state
        .engine
        .cancel_task(&local_id, delete_server_session)
        .await;
    Ok(())
}

#[tauri::command]
async fn desktop_pause_all(state: State<'_, AppState>) -> Result<(), String> {
    state.engine.pause_all().await;
    Ok(())
}

#[tauri::command]
async fn desktop_resume_all(state: State<'_, AppState>) -> Result<(), String> {
    state.engine.resume_all().await;
    Ok(())
}

#[tauri::command]
async fn desktop_clear_completed(state: State<'_, AppState>) -> Result<(), String> {
    state.engine.clear_completed().await;
    Ok(())
}

#[tauri::command]
async fn desktop_get_config(state: State<'_, AppState>) -> Result<DesktopTransferConfig, String> {
    Ok(state.engine.get_config().await)
}

#[tauri::command]
async fn desktop_update_config(
    state: State<'_, AppState>,
    config: DesktopTransferConfig,
) -> Result<DesktopTransferConfig, String> {
    Ok(state.engine.update_config(config).await)
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_notification::init())
        .setup(|app| {
            let data_dir = app
                .path()
                .app_data_dir()
                .unwrap_or_else(|_| std::env::temp_dir().join("dropdock-desktop"));
            let nodes = Arc::new(NodeStore::load(data_dir.clone()));
            let engine = TransferEngine::load(data_dir, Arc::clone(&nodes));

            tray::setup_tray(app, Arc::clone(&engine))?;

            let eng_attach = Arc::clone(&engine);
            let handle = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                eng_attach.attach_app(handle).await;
            });

            app.manage(AppState { nodes, engine });
            Ok(())
        })
        .on_window_event(|window, event| match event {
            WindowEvent::CloseRequested { api, .. } => {
                // Keep background transfers running in the system tray instead of exiting.
                let _ = window.hide();
                api.prevent_close();
            }
            WindowEvent::DragDrop(DragDropEvent::Drop { paths, .. }) => {
                let raw: Vec<String> = paths
                    .into_iter()
                    .map(|p| p.to_string_lossy().to_string())
                    .collect();
                if !raw.is_empty() {
                    let _ = window.emit("desktop-files-dropped", raw);
                }
            }
            _ => {}
        })
        .invoke_handler(tauri::generate_handler![
            nodes_list,
            nodes_save,
            nodes_update_token,
            nodes_delete,
            nodes_probe,
            nodes_ping_url,
            desktop_pick_files,
            desktop_pick_folder,
            desktop_tasks_list,
            desktop_enqueue_paths,
            desktop_pause_task,
            desktop_resume_task,
            desktop_cancel_task,
            desktop_pause_all,
            desktop_resume_all,
            desktop_clear_completed,
            desktop_get_config,
            desktop_update_config,
        ])
        .run(tauri::generate_context!())
        .expect("error while running DropDock Desktop");
}
