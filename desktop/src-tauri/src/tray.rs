use crate::uploader::TransferEngine;
use std::sync::Arc;
use tauri::menu::{Menu, MenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{App, Manager};

pub fn setup_tray(app: &App, engine: Arc<TransferEngine>) -> tauri::Result<()> {
    let show_item = MenuItem::with_id(app, "show", "显示 DropDock", true, None::<&str>)?;
    let pause_item = MenuItem::with_id(app, "pause_all", "全部暂停上传", true, None::<&str>)?;
    let resume_item = MenuItem::with_id(app, "resume_all", "全部继续上传", true, None::<&str>)?;
    let quit_item = MenuItem::with_id(app, "quit", "退出 DropDock", true, None::<&str>)?;

    let menu = Menu::with_items(app, &[&show_item, &pause_item, &resume_item, &quit_item])?;

    let mut builder = TrayIconBuilder::with_id("dropdock-tray")
        .menu(&menu)
        .tooltip("DropDock — 后台断点续传运行中")
        .show_menu_on_left_click(false)
        .on_menu_event(move |app_handle, event| match event.id().as_ref() {
            "show" => {
                if let Some(win) = app_handle.get_webview_window("main") {
                    let _ = win.show();
                    let _ = win.unminimize();
                    let _ = win.set_focus();
                }
            }
            "pause_all" => {
                let eng = Arc::clone(&engine);
                tauri::async_runtime::spawn(async move {
                    eng.pause_all().await;
                });
            }
            "resume_all" => {
                let eng = Arc::clone(&engine);
                tauri::async_runtime::spawn(async move {
                    eng.resume_all().await;
                });
            }
            "quit" => {
                app_handle.exit(0);
            }
            _ => {}
        })
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                let app_handle = tray.app_handle();
                if let Some(win) = app_handle.get_webview_window("main") {
                    let _ = win.show();
                    let _ = win.unminimize();
                    let _ = win.set_focus();
                }
            }
        });

    if let Some(icon) = app.default_window_icon().cloned() {
        builder = builder.icon(icon);
    }

    builder.build(app)?;
    Ok(())
}
