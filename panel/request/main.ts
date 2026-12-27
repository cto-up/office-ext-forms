import { connect } from "office-ext-sdk";
import { defineParts, OfficeButton, OfficeField } from "office-ext-sdk/parts";
import { createApp } from "vue";
import App from "./App.vue";
import "./request.css";

defineParts(OfficeButton, OfficeField);
void connect().then((app) => createApp(App, { app }).mount("#app"));
