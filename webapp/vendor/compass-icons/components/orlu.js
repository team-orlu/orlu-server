"use strict";
var __rest = (this && this.__rest) || function (s, e) {
    var t = {};
    for (var p in s) if (Object.prototype.hasOwnProperty.call(s, p) && e.indexOf(p) < 0)
        t[p] = s[p];
    if (s != null && typeof Object.getOwnPropertySymbols === "function")
        for (var i = 0, p = Object.getOwnPropertySymbols(s); i < p.length; i++) {
            if (e.indexOf(p[i]) < 0 && Object.prototype.propertyIsEnumerable.call(s, p[i]))
                t[p[i]] = s[p[i]];
        }
    return t;
};
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
const react_1 = __importDefault(require("react"));
const OrluIcon = (_a) => {
    var { size, color } = _a, rest = __rest(_a, ["size", "color"]);
    return (react_1.default.createElement("svg", Object.assign({ xmlns: "http://www.w3.org/2000/svg", version: "1.1", width: size || '1em', height: size || '1em', fill: color || 'currentColor', viewBox: "0 0 24 24" }, rest),
        react_1.default.createElement("path", { d: "M9.613 6.826C9.7 6.864 9.787 6.901 9.878 6.939C10.616 7.281 11.222 7.733 11.776 8.329C11.849 8.395 11.924 8.462 11.999 8.531C12.313 8.374 12.481 8.241 12.729 8.003C14.004 6.844 15.359 6.452 17.063 6.462C18.345 6.526 19.515 7.134 20.436 8.019C21.593 9.341 22.028 10.693 21.999 12.439C21.898 13.95 21.182 15.173 20.095 16.2C18.696 17.402 17.211 17.664 15.408 17.563C13.856 17.284 12.775 16.157 11.914 14.922L11.744 14.666C11.699 14.729 11.655 14.792 11.609 14.857C10.688 16.127 9.601 17.261 7.994 17.563C6.327 17.681 5.15 17.347 3.888 16.259C2.848 15.28 2.097 14.067 2 12.612C1.988 10.794 2.374 9.409 3.659 8.081C5.244 6.583 7.54 5.921 9.613 6.826ZM14.385 10.065C14.108 10.392 13.852 10.728 13.619 11.087C13.547 11.193 13.475 11.299 13.4 11.408C13.343 11.578 13.312 11.668 13.311 11.758C13.31 11.859 13.346 11.961 13.423 12.178C13.507 12.321 13.59 12.463 13.677 12.611C13.721 12.686 13.765 12.761 13.81 12.837C14.316 13.679 14.903 14.464 15.834 14.837C16.68 14.947 17.349 14.817 18.05 14.325C18.66 13.8 19.025 13.187 19.105 12.379C19.131 11.486 19.002 10.85 18.454 10.123C17.865 9.543 17.32 9.24 16.5 9.181C15.661 9.235 15.008 9.502 14.385 10.065ZM5.523 10.15C4.979 10.877 4.777 11.547 4.841 12.451C5.066 13.304 5.462 13.914 6.12 14.496C6.65 14.791 7.048 14.904 7.653 14.837C8.844 14.434 9.29 13.49 9.869 12.451C9.944 12.329 10.019 12.206 10.096 12.08C10.287 11.749 10.448 11.455 10.551 11.087C10.333 10.656 10.333 10.656 9.954 10.32C9.861 10.215 9.768 10.11 9.672 10.001C8.375 8.858 6.761 9.004 5.523 10.15Z" })));
};
exports.default = OrluIcon;
