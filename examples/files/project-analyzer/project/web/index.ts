import { fetchItems } from "./api";

// TODO: render a table instead of logging
fetchItems().then((items) => console.log(items));
