import { Navigate, Route, Routes } from "react-router-dom";
import { useState } from "react";
import Login from "./pages/Login";
import Dashboard from "./pages/Dashboard";
import { getToken } from "./lib/api";

export default function App() {
  const [authed, setAuthed] = useState<boolean>(!!getToken());

  return (
    <Routes>
      <Route
        path="/login"
        element={
          authed ? <Navigate to="/" replace /> : <Login onAuthed={() => setAuthed(true)} />
        }
      />
      <Route
        path="/"
        element={
          authed ? (
            <Dashboard onLoggedOut={() => setAuthed(false)} />
          ) : (
            <Navigate to="/login" replace />
          )
        }
      />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
