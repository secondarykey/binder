import { Paper } from "@mui/material";

import BinderRegister from "../components/BinderRegister";

import Editor from "../components/editor/Component";
import AssetViewer from "../components/AssetViewer";
import BinderHistory from "../components/BinderHistory";
import BinderRemote from "../components/BinderRemote";

import { Routes, Route } from "react-router";

import { Hidden } from "./App";

import "../assets/Content.css"

/**
 * コンテンツ表示部分
 * <pre>
 * URLによりコンポーネントを切り替える
 * タイトルバーは App.jsx に移動済み
 * </pre>
 * @param {{ openingDir?: string }} props openingDir は開いている途中のバインダー（履歴一覧に印を出す）
 * @returns
 */
function Content(props) {

  return (
    <Paper id="contentViewer">
      {/**
        * ここが分岐点になります
        */}
      <Paper id="content">

        <Routes>
          <Route path="/" element={<BinderHistory openingDir={props.openingDir} />} />
          <Route path="/file/new" element={<BinderRegister />} />
          <Route path="/file/remote" element={<BinderRemote />} />

          <Route path="/assets/view/:id" element={<AssetViewer />} />

          <Route path="/editor/:mode/:id" element={<Editor />} />

        </Routes>

      </Paper>
    </Paper>
  );
}

export default Content;
